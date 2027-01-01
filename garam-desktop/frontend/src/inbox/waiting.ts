import { useCallback, useEffect, useRef, useState } from "react";

import { readApplications, SEATS_CHANGED } from "./applications";
import { drawnCard, waitsInInbox } from "../chat/cardsPort";
import { type HubCard, type HubCore, OWNER } from "../core/hub";
import { seatWaits } from "./InboxSeat";
import { botChats } from "../core/orgChats";
import { unreadOrg } from "../core/orgReads";
import { waits } from "./SiteAddress";
import type { Core } from "../core/place";
import { answeredInTime, TASK_CHANGED, type TaskCalls } from "../core/tasks";

// How long after one answer the platform is asked again: the count is
// a hint beside the menu, not a live feed.
const REFRESH_MS = 30_000;

// How many open items wait on the work boards of the organization's
// products (ADR-0266); zero for this PC only, or while the platform
// does not answer.
export function useWaitingCount(
  core: Pick<Core, "orgProducts">,
  org: string | undefined,
) {
  const [count, setCount] = useState(0);
  useEffect(() => {
    if (!org) {
      setCount(0);
      return;
    }
    let current = true;
    let next: ReturnType<typeof setTimeout>;
    const again = () => {
      core
        .orgProducts(org)
        .then(
          (products) =>
            current &&
            setCount(products.reduce((sum, one) => sum + one.openItems, 0)),
          () => current && setCount(0),
        )
        .finally(() => {
          if (current) next = setTimeout(again, REFRESH_MS);
        });
    };
    again();
    return () => {
      current = false;
      clearTimeout(next);
    };
  }, [core, org]);
  return count;
}

// How many tasks wait for the person in every space (ADR-0377's
// `counts.yours`); zero where no tasks are kept or none was read.
export function useYoursCount(
  calls: TaskCalls | undefined,
  shown: string | undefined,
  // Told whether an organization's tasks are missing from the count.
  partial?: (missing: boolean) => void,
) {
  const read = useCallback(async () => {
    const list = await answeredInTime(calls!.inbox());
    partial?.(list.orgsUnread || !!list.orgs?.some(unreadOrg));
    return list.counts.yours;
  }, [calls, partial]);
  return useMenuCount(calls && read, shown);
}

// How many of the person's bots' questions, requests for more access and
// held messages, tasks and comments, and the changed addresses of their
// sites, wait for their decision.
export function useHeldCount(
  core: Pick<
    HubCore,
    | "openCards"
    | "orgCards"
    | "ownerAsks"
    | "grantRequests"
    | "heldMessages"
    | "heldTasks"
    | "heldComments"
    | "siteAddresses"
  >,
  shown: string | undefined,
) {
  const read = useCallback(async () => {
    // One that does not answer adds nothing and hides none of the rest.
    // A card that points at something listed here adds nothing while
    // that is what is listed.
    const cards = async (read: Promise<HubCard[]>) =>
      (await read).map(drawnCard).filter(waitsInInbox);
    const all = await Promise.allSettled([
      answeredInTime(cards(core.openCards())),
      answeredInTime(cards(core.orgCards())),
      answeredInTime(core.ownerAsks()),
      answeredInTime(core.grantRequests()),
      answeredInTime(core.heldMessages()),
      answeredInTime(core.heldTasks()),
      answeredInTime(core.heldComments()),
      answeredInTime(core.siteAddresses().then((all) => all.filter(waits))),
    ]);
    return all.reduce(
      (sum, one) =>
        sum + (one.status === "fulfilled" ? (one.value?.length ?? 0) : 0),
      0,
    );
  }, [core]);
  return useMenuCount(read, shown);
}

// What waits of the organizations' seats (ADR-0394): the requests and
// changed instructions for the person's bots, the skills their bots
// wait to be accepted for (ADR-0429), and the applications for the
// seats they keep in `orgs`, ids joined with spaces.
export function useSeatCount(
  core: Core | undefined,
  shown: string | undefined,
  orgs = "",
  account = "",
) {
  const read = useCallback(async () => {
    // The seats of the person's bots failing to be read hides none of
    // the applications.
    const [[mine], applied] = await Promise.all([
      Promise.allSettled([answeredInTime(core!.seats())]),
      readApplications(core!, account, orgs ? orgs.split(" ") : []),
    ]);
    const asked =
      mine.status === "fulfilled"
        ? mine.value.filter(seatWaits).length +
          mine.value.filter((seat) => seat.skillsWaiting > 0).length
        : 0;
    return asked + applied.list.length;
  }, [core, orgs, account]);
  return useMenuCount(core && read, shown, SEATS_CHANGED);
}

// Sent as an open chat is read, so the mark beside Chat is read again.
export const CHAT_READ = "garam:chat-read";

export interface UnreadChat {
  bot: string;
  name: string;
  message: string;
  body: string;
  // What the bot's task failed for, where body is only an English sentence
  // of it.
  failed?: string;
  unread: number;
  // Whether the other one wrote the last message.
  fromBot: boolean;
  // Where it was read: an organization's id, or empty for this PC.
  source: string;
}

export interface UnreadChats {
  chats: UnreadChat[];
  // Where this read answered whole.
  sources: string[];
}

// The chats the owner has not read, and how many messages they are, in
// the chats the list of them opens: with this PC's bots and with the bots on the clusters of
// the organizations, whose ids orgs joins with spaces. An organization
// that does not answer adds nothing.
export function useUnreadChats(
  core: Pick<
    HubCore,
    "conversations" | "orgChats" | "participants" | "chatBots"
  >,
  shown: string | undefined,
  orgs: string,
) {
  // The bots each organization last answered, counted by while it is
  // asked again, so one that does not answer holds no count back.
  const offered = useRef(new Map<string, { grn: string; name: string }[]>());
  const read = useCallback(async () => {
    const ids = orgs ? orgs.split(" ") : [];
    const [here, there, participants, placed] = await Promise.all([
      answeredInTime(core.conversations(OWNER)),
      orgs
        ? answeredInTime(core.orgChats(ids)).catch(() => undefined)
        : undefined,
      answeredInTime(core.participants()),
      Promise.all(
        ids.map((org) => {
          const known = offered.current.get(org);
          const kept = answeredInTime(core.chatBots(org)).then(
            (bots) => {
              offered.current.set(org, bots);
              return bots;
            },
            () => offered.current.get(org) ?? [],
          );
          return known ?? kept;
        }),
      ),
    ]);
    const names = new Map([
      ...participants
        .filter((one) => one.kind === "bot")
        .map((one) => [one.id, one.name] as const),
      ...placed.flat().map((one) => [one.grn, one.name] as const),
    ]);
    const chats: UnreadChat[] = [
      ...here.map((one) => ({
        bot: one.with,
        message: one.last.id,
        body: one.last.body,
        unread: one.unread,
        fromBot: one.last.sender === one.with,
        source: "",
        archived: one.archived,
      })),
      ...botChats(there).map((one) => ({
        bot: one.with,
        message: one.lastId ?? "",
        body: one.lastBody ?? "",
        failed: one.lastFailure,
        unread: one.unread,
        fromBot: one.lastSender === one.with,
        source: one.org,
        archived: !!one.archived,
      })),
    ].flatMap(({ archived, ...one }) => {
      const name = names.get(one.bot);
      return name !== undefined && !archived && one.unread > 0
        ? [{ ...one, name }]
        : [];
    });
    const answered = (there?.orgs ?? [])
      .filter((one) => !unreadOrg(one) && offered.current.has(one.org))
      .map((one) => one.org);
    return { chats, sources: ["", ...answered] };
  }, [core, orgs]);
  const found = useMenuRead<UnreadChats | undefined>(
    read,
    shown,
    undefined,
    CHAT_READ,
  );
  return {
    count: found?.chats.reduce((sum, one) => sum + one.unread, 0) ?? 0,
    read: found,
  };
}

function useMenuCount(
  read: (() => Promise<number>) | undefined,
  shown: string | undefined,
  changed?: string,
) {
  return useMenuRead(read, shown, 0, changed);
}

// What a row of the menu is drawn from, none where it is not read. It is
// read again as `shown` changes, which is as the person leaves what
// they answered, and at each event named changed.
function useMenuRead<T>(
  read: (() => Promise<T>) | undefined,
  shown: string | undefined,
  none: T,
  changed: string = TASK_CHANGED,
) {
  const [value, setValue] = useState(none);
  // Counted up to read at once.
  const [asked, setAsked] = useState(0);
  useEffect(() => {
    const ask = () => setAsked((n) => n + 1);
    addEventListener(changed, ask);
    return () => removeEventListener(changed, ask);
  }, [changed]);
  useEffect(() => {
    if (!read) return;
    let current = true;
    let next: ReturnType<typeof setTimeout>;
    const again = () => {
      read()
        .then(
          (found) => current && setValue(() => found),
          () => current && setValue(() => none),
        )
        .finally(() => {
          if (current) next = setTimeout(again, REFRESH_MS);
        });
    };
    again();
    return () => {
      current = false;
      clearTimeout(next);
    };
  }, [read, shown, asked, none]);
  return value;
}

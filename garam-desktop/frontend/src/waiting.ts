import { useCallback, useEffect, useRef, useState } from "react";

import { type HubCore, OWNER } from "./hub";
import { seatWaits } from "./InboxSeat";
import { botChats } from "./orgChats";
import { unreadOrg } from "./orgReads";
import type { Core } from "./place";
import { answeredInTime, TASK_CHANGED, type TaskCalls } from "./tasks";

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

// How many tasks and comments bots are held from giving or making,
// which wait for the person's decision.
export function useHeldCount(
  core: Pick<HubCore, "heldTasks" | "heldComments">,
  shown: string | undefined,
) {
  const read = useCallback(async () => {
    const all = await Promise.all([
      answeredInTime(core.heldTasks()),
      answeredInTime(core.heldComments()),
    ]);
    return all[0].length + all[1].length;
  }, [core]);
  return useMenuCount(read, shown);
}

// How many requests for a bot of the person's wait for an answer
// (ADR-0394).
export function useSeatCount(
  core: Pick<Core, "seats"> | undefined,
  shown: string | undefined,
) {
  const read = useCallback(
    async () => (await answeredInTime(core!.seats())).filter(seatWaits).length,
    [core],
  );
  return useMenuCount(core && read, shown);
}

// Sent as an open chat is read, so the mark beside Chat is read again.
export const CHAT_READ = "garam:chat-read";

export interface UnreadChat {
  bot: string;
  name: string;
  message: string;
  body: string;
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
) {
  return useMenuRead(read, shown, 0);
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

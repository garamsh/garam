import { useCallback, useEffect, useRef, useState } from "react";

import { type HubCore, OWNER } from "./hub";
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

// Sent as an open chat is read, so the mark beside Chat is read again.
export const CHAT_READ = "garam:chat-read";

// How many chat messages the owner has not read, in the chats the list
// of them opens: with this PC's bots and with the bots on the clusters of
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
  const offered = useRef(new Map<string, string[]>());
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
          const asked = answeredInTime(core.chatBots(org)).then(
            (bots) => bots.map((one) => one.grn),
            () => offered.current.get(org) ?? [],
          );
          const kept = asked.then((grns) => {
            offered.current.set(org, grns);
            return grns;
          });
          return known ?? kept;
        }),
      ),
    ]);
    const opens = new Set([
      ...participants.filter((one) => one.kind === "bot").map((one) => one.id),
      ...placed.flat(),
    ]);
    return [...here, ...botChats(there)]
      .filter((one) => opens.has(one.with) && !one.archived)
      .reduce((sum, one) => sum + one.unread, 0);
  }, [core, orgs]);
  return useMenuCount(read, shown, CHAT_READ);
}

// A count beside a row of the menu, zero where it is not read. It is
// read again as `shown` changes, which is as the person leaves what
// they answered, and at each event named changed.
function useMenuCount(
  read: (() => Promise<number>) | undefined,
  shown: string | undefined,
  changed: string = TASK_CHANGED,
) {
  const [count, setCount] = useState(0);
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
          (n) => current && setCount(n),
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
  }, [read, shown, asked]);
  return count;
}

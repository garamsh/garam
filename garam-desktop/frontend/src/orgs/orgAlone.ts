import { useCallback, useEffect, useRef, useState } from "react";

import type { OrgMailPage } from "../core/orgMail";
import { type OrgRead, unreadOrg } from "../core/orgReads";
import type { InboxNotices, InboxTasks, OrgInbox } from "../core/tasks";
import { usePolled } from "../lib/usePolled";

// What was read of one organization alone; a part it has none of where
// there is nothing to read it with or the read failed.
export type OrgPart = Partial<OrgInbox> & { mail?: OrgMailPage };

// The organizations asked for again, each read alone as often as the
// lists are, or every so often where that is given, until the list of
// every organization holds it (ADR-0398 decision 7). One that fails
// keeps its last answer and holds no other back. read must keep its
// identity between renders.
export function useOrgsAlone<P = OrgPart>(
  read: (org: string) => Promise<P>,
  every?: number,
) {
  const [asked, setAsked] = useState<string[]>([]);
  const last = useRef(new Map<string, P>());
  const readAsked = useCallback(async () => {
    await Promise.allSettled(
      asked.map(async (org) => last.current.set(org, await read(org))),
    );
    return asked.flatMap((org) => {
      const part = last.current.get(org);
      return part === undefined ? [] : [[org, part] as const];
    });
  }, [asked, read]);
  const { data, refresh } = usePolled(readAsked, every);
  const parts = (data ?? []).flatMap(([org, part]) =>
    asked.includes(org) ? [part] : [],
  );
  const retry = useCallback(
    (org: string) => {
      setAsked((was) => (was.includes(org) ? was : [...was, org]));
      refresh();
    },
    [refresh],
  );
  // Reads no longer the organizations that are not among those given.
  const keep = useCallback((unread: string) => {
    const still = unread.split(" ");
    setAsked((was) =>
      was.every((org) => still.includes(org))
        ? was
        : was.filter((org) => still.includes(org)),
    );
  }, []);
  return { parts, retry, keep, refresh };
}

// Drops from those read alone what the lists of every organization now
// hold.
export function useKept(
  keep: (unread: string) => void,
  reads: OrgRead[],
): void {
  const unread = reads
    .filter(unreadOrg)
    .map((one) => one.org)
    .sort()
    .join(" ");
  useEffect(() => keep(unread), [keep, unread]);
}

// The list with what was read alone of the organizations it lacks, in
// the list's order. A part adds nothing where the list holds its
// organization, or where it does not say it read it.
export function filled<
  K extends string,
  L extends Record<K, unknown[]> & { orgs?: OrgRead[] },
>(
  whole: L | undefined,
  parts: (L | undefined)[],
  key: K,
  order: (a: L[K][number], b: L[K][number]) => number,
): L | undefined {
  let out = whole;
  for (const part of parts) {
    const read = part?.orgs?.find((one) => !unreadOrg(one));
    if (!read || !out?.orgs?.some((o) => o.org === read.org && unreadOrg(o)))
      continue;
    out = {
      ...out,
      [key]: [...out[key], ...part![key]].sort(order),
      orgs: out.orgs.map((o) => (o.org === read.org ? read : o)),
    };
  }
  return out;
}

const time = (at: unknown) => Date.parse((at as string) || "") || 0;

export const latestMove = (
  a: InboxTasks["tasks"][number],
  b: InboxTasks["tasks"][number],
) => time(b.last.at) - time(a.last.at);
export const latestDone = (
  a: InboxTasks["tasks"][number],
  b: InboxTasks["tasks"][number],
) => time(b.doneAt) - time(a.doneAt);
export const latestNotice = (
  a: InboxNotices["notices"][number],
  b: InboxNotices["notices"][number],
) => time(b.at) - time(a.at);
export const latestMail = (
  a: OrgMailPage["mail"][number],
  b: OrgMailPage["mail"][number],
) => time(b.sentAt) - time(a.sentAt);

// The tasks with those of the organizations read alone, and their
// counts.
export function filledTasks(
  whole: InboxTasks | undefined,
  parts: (InboxTasks | undefined)[],
  order: typeof latestMove,
): InboxTasks | undefined {
  return parts.reduce((list, part) => {
    const next = filled(list, [part], "tasks", order);
    if (!next || next === list || !part?.counts) return next;
    const counts = { ...next.counts };
    for (const stage of Object.keys(counts) as (keyof typeof counts)[])
      counts[stage] += part.counts[stage] ?? 0;
    return { ...next, counts };
  }, whole);
}

import type { InboxRead, InboxRow, WorkingTask } from "./model";

// The rows of one link, drawn as one line with the newest on top. `rows`
// run from the oldest to the newest.
export interface Group {
  key: string;
  rows: readonly InboxRow[];
}

/**
 * The row a group's line and pane are headed by: the open question, else
 * the one that has ended, else the newest.
 */
export function headOf(group: Group): InboxRow {
  return (
    group.rows.findLast(open) ??
    group.rows.findLast((row) => row.outcome) ??
    group.rows[group.rows.length - 1]
  );
}

/** A question or a request that is still open. */
export const open = (row: InboxRow) => !!row.ask && !row.outcome;

/**
 * Rows of one link become one group, in the order the newest of each
 * came. Two open questions are never one group, since each takes its own
 * answer.
 */
export function groupsOf(rows: readonly InboxRow[]): Group[] {
  const newest = [...rows].sort((a, b) => b.at.localeCompare(a.at));
  const groups = new Map<string, InboxRow[]>();
  const asked = new Set<string>();
  for (const row of newest) {
    const key =
      open(row) && asked.has(row.link) ? `${row.link}#${row.id}` : row.link;
    if (open(row)) asked.add(row.link);
    const held = groups.get(key);
    if (held) held.unshift(row);
    else groups.set(key, [row]);
  }
  return [...groups].map(([key, held]) => ({ key, rows: held }));
}

export interface Sections {
  yours: Group[];
  working: readonly WorkingTask[];
  news: Group[];
}

/**
 * The open list's three parts: what waits for the reader, what is being
 * done for them, and what else came. A task that has a row in the first
 * is not listed as being done.
 */
export function sectionsOf(read: InboxRead): Sections {
  const groups = groupsOf(read.rows.filter((row) => !settled(row)));
  // A row put off is not waiting until its time.
  const waits = (group: Group) =>
    group.rows.some((row) => row.turn && !putOff(row));
  const yours = groups.filter(waits);
  const taken = new Set(yours.map((group) => headOf(group).link));
  return {
    yours,
    working: read.working.filter((task) => !taken.has(task.link)),
    news: groups.filter((group) => !waits(group)),
  };
}

/** Whether a row is put off and its time has not come. */
export const putOff = (row: InboxRow) =>
  !!row.later && Date.parse(row.later) > Date.now();

/** A row put away, or one whose question ended without the reader. */
export const settled = (row: InboxRow) => row.done || !!row.outcome;

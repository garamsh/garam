import type { InboxRead, InboxRow, OwnTask } from "./model";

// What a link is of: the link without its place, as `#comment=` or
// `#question=`. Rows of one thing are of one link (listMyInbox).
export const thingOf = (link: string) => link.split("#", 1)[0];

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
    const link = thingOf(row.link);
    const key = open(row) && asked.has(link) ? `${link}#${row.id}` : link;
    if (open(row)) asked.add(link);
    const held = groups.get(key);
    if (held) held.unshift(row);
    else groups.set(key, [row]);
  }
  return [...groups].map(([key, held]) => ({ key, rows: held }));
}

// A line of the reader's turn: the rows of a link, or a task of theirs
// that no row stands for.
export interface Turn {
  key: string;
  at: string;
  group?: Group;
  // The reader's own task the line is of.
  task?: OwnTask;
}

export interface Sections {
  yours: Turn[];
  news: Group[];
}

/**
 * The open list's two parts: what waits for the reader, and what else
 * came. The reader's own task waits until it ends, by its rows where it
 * has them and by itself where it has none.
 */
export function sectionsOf(
  read: Pick<InboxRead, "rows" | "mine">,
  holding?: Holding,
): Sections {
  const groups = groupsOf(read.rows.filter((row) => !settled(row, holding)));
  const own = ownOf(read);
  // A row put off is not waiting until its time.
  const waits = (group: Group) =>
    own.has(thingOf(headOf(group).link)) || group.rows.some(asks);
  const yours: Turn[] = groups.filter(waits).map((group) => ({
    key: group.key,
    at: group.rows[group.rows.length - 1].at,
    group,
    task: own.get(thingOf(headOf(group).link)),
  }));
  const listed = new Set(groups.map((group) => thingOf(headOf(group).link)));
  for (const [link, task] of own)
    if (!listed.has(link)) yours.push({ key: link, at: task.at, task });
  return {
    yours: yours.sort((a, b) => Date.parse(b.at) - Date.parse(a.at)),
    news: groups.filter((group) => !waits(group)),
  };
}

// A row that waits for the reader: theirs to act on, neither ended nor
// put off.
const asks = (row: InboxRow) => row.turn && !row.outcome && !putOff(row);

// The reader's tasks by link, but for one they put off.
function ownOf({ rows, mine }: Pick<InboxRead, "rows" | "mine">) {
  const off = new Set(
    rows
      .filter((row) => !row.done && putOff(row))
      .map((row) => thingOf(row.link)),
  );
  return new Map(
    mine.filter((task) => !off.has(task.link)).map((task) => [task.link, task]),
  );
}

/**
 * How many lines wait for the reader: garam's own count, and the lines
 * garam counted none of. It counts a line of a task of theirs in an
 * organization, or of a row of its own that waits; `here` tells the rows
 * that are not its.
 */
export function yoursCount(
  garam: number,
  read: Pick<InboxRead, "rows" | "mine">,
  here: (row: InboxRow) => boolean,
): number {
  return (
    garam +
    sectionsOf(read).yours.filter(
      ({ group, task }) =>
        !task?.space && !group?.rows.some((row) => !here(row) && asks(row)),
    ).length
  );
}

/**
 * The rows listed as done. A row the reader put away by hand is left
 * out while its task is still theirs, which the reader's turn lists.
 */
export function doneOf(
  read: Pick<InboxRead, "rows" | "mine">,
  holding?: Holding,
): InboxRow[] {
  const own = ownOf(read);
  return read.rows.filter(
    (row) =>
      settled(row, holding) && (!!row.outcome || !own.has(thingOf(row.link))),
  );
}

/** Whether a row is put off and its time has not come. */
export const putOff = (row: InboxRow) =>
  !!row.later && Date.parse(row.later) > Date.now();

/** Rows that stay where they were, though read since. */
export type Holding = ReadonlySet<string>;

/** A question that ended and that the reader has not seen yet. */
export const unseen = (row: InboxRow) =>
  !row.done && !!row.outcome && !row.read;

/**
 * A row put away, or one whose question ended and was seen. One that
 * ended unseen is news until it is read.
 */
export const settled = (row: InboxRow, holding?: Holding) =>
  row.done || (!!row.outcome && row.read && !holding?.has(row.id));

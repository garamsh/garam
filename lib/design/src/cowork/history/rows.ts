import type { Version } from "../port/model";

export type HistoryRow =
  | { kind: "one"; v: Version }
  // A bot's task: the versions from its start to its end, newest
  // first, whoever else wrote in between; `start` is the page as it
  // stood before the task.
  | {
      kind: "task";
      who: string;
      cause: string;
      start?: Version;
      items: Version[];
    };

// The history's lines, newest first: a bot's task is one line, any
// other version one line of its own.
export function historyRows(newestFirst: Version[]): HistoryRow[] {
  const rows: HistoryRow[] = [];
  let open: Extract<HistoryRow, { kind: "task" }> | null = null;
  for (const v of [...newestFirst].reverse()) {
    if (v.task === "start" && v.cause) {
      open = { kind: "task", who: v.by, cause: v.cause, start: v, items: [v] };
      rows.push(open);
      continue;
    }
    if (open) {
      open.items.unshift(v);
      if (v.task === "end" && v.by === open.who) open = null;
      continue;
    }
    rows.push({ kind: "one", v });
  }
  return rows.reverse();
}

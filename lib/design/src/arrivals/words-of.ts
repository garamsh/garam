// What a row is called in the words the app holds.
import type { InboxRow } from "./model";
import type { Word } from "./words";

export type T = (word: Word, values?: Record<string, string>) => string;

/** A row's title, or what stands for one that cannot be read. */
export function titleOf(t: T, row: InboxRow) {
  if (row.preview === "read") return row.title;
  if (row.preview === "hidden") return t("arrivals.doc.hidden");
  return row.link;
}

/**
 * The word at a line's end: how it ended where it has, what came
 * otherwise, and how many came where there are several.
 */
export function whyOf(t: T, row: InboxRow, count: number) {
  const { outcome } = row;
  if (outcome) {
    if (outcome.takenBack) return t("arrivals.answer.takenBack");
    return outcome.label ?? outcome.words ?? t("arrivals.why.answered");
  }
  if (row.done && row.what === "mail") return t("arrivals.why.replied");
  const why = t(`arrivals.why.${row.what}`);
  return count > 1 ? t("arrivals.news.count", { why, n: String(count) }) : why;
}

/** What one of several rows of a thing says, in its words or the app's. */
export function newsOf(t: T, row: InboxRow) {
  if (row.line) return row.line;
  return row.what === "company" ? titleOf(t, row) : whyOf(t, row, 1);
}

/** Who a line is from: its head's sender, and how many others. */
export function senderOf(t: T, head: InboxRow, rows: readonly InboxRow[]) {
  const name = head.from?.name;
  if (name === undefined) return undefined;
  const others = new Set(rows.flatMap((row) => row.from?.id ?? []));
  others.delete(head.from!.id);
  return others.size > 0
    ? t("arrivals.andOthers", { name, n: String(others.size) })
    : name;
}

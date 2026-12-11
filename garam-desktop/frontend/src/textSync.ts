import * as Y from "yjs";

// What changed between two texts: the span of before that is replaced,
// and by what. Equal texts change nothing.
export interface TextChange {
  start: number;
  end: number;
  inserted: string;
}

// The one change that turns before into after, found by trimming what
// both keep at either end.
export function changeBetween(before: string, after: string): TextChange {
  let start = 0;
  const shortest = Math.min(before.length, after.length);
  while (start < shortest && before[start] === after[start]) start++;
  let end = before.length;
  let stop = after.length;
  while (end > start && stop > start && before[end - 1] === after[stop - 1]) {
    end--;
    stop--;
  }
  return { start, end, inserted: after.slice(start, stop) };
}

// Makes text read as next, by the change between them alone, so what
// others typed elsewhere in it stays.
export function writeText(text: Y.Text, next: string) {
  const { start, end, inserted } = changeBetween(text.toString(), next);
  if (start === end && !inserted) return;
  text.doc?.transact(() => {
    if (end > start) text.delete(start, end - start);
    if (inserted) text.insert(start, inserted);
  });
}

// A selection kept through other editors' changes, as positions in the
// Yjs text that move with it.
export function holdSelection(text: Y.Text, start: number, end: number) {
  const at = (i: number) => Y.createRelativePositionFromTypeIndex(text, i);
  const [a, b] = [at(start), at(end)];
  return () => {
    const doc = text.doc;
    const index = (p: Y.RelativePosition) =>
      doc ? Y.createAbsolutePositionFromRelativePosition(p, doc)?.index : null;
    return { start: index(a) ?? start, end: index(b) ?? end };
  };
}

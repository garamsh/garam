import type { LaidLine } from "./markdown";

// Where a person is in a page is said as a position in its body. The
// screen draws lines, so a position is turned into a line and the drawn
// characters before it, and back.

// The position in the body with `drawn` characters of the line before it.
export function bodyOffset(line: LaidLine, drawn: number): number {
  let left = drawn;
  let after = 0;
  for (const run of line.runs) {
    if (left <= run.text.length)
      return line.at + (run.end === undefined ? run.at + left : run.end);
    left -= run.text.length;
    after = run.end ?? run.at + run.text.length;
  }
  return line.at + after;
}

// The line a position of the body is in and the drawn characters before
// it there.
export function drawnPlace(
  lines: LaidLine[],
  offset: number,
): { id: string; drawn: number } | null {
  const line = lines.findLast((l) => l.at <= offset);
  if (!line) return null;
  const within = Math.min(offset, line.end) - line.at;
  let drawn = 0;
  for (const run of line.runs) {
    if (within <= run.at) break;
    drawn +=
      run.end === undefined
        ? Math.min(run.text.length, within - run.at)
        : run.text.length;
  }
  return { id: line.block.id, drawn };
}

// Where a position of one text is in another that differs from it in one
// stretch, as a page on the screen does from the one its writing is kept
// in while an edit is on its way. A position inside what differs goes to
// where that stretch begins.
export function shifted(from: string, to: string, offset: number): number {
  const least = Math.min(from.length, to.length);
  let head = 0;
  while (head < least && from[head] === to[head]) head++;
  if (offset <= head) return offset;
  let tail = 0;
  while (
    tail < least - head &&
    from[from.length - 1 - tail] === to[to.length - 1 - tail]
  )
    tail++;
  return offset >= from.length - tail ? offset - from.length + to.length : head;
}

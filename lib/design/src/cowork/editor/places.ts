import type { LaidLine } from "./markdown";

// Between words as they are drawn in the lines of a page and where they
// stand in its body: what a comment is held to (ADR-0379 decision 2).

// A point in a page: a character of a line, counted as its caret is.
export interface Spot {
  block: string;
  at: number;
}

// Where words stand in the body, in UTF-16 code units.
export interface Stretch {
  start: number;
  end: number;
}

// The run the character `at` of a line is in, and how far into it.
function runAt(line: LaidLine, at: number) {
  let left = at;
  for (const run of line.runs) {
    if (left < run.text.length) return { run, left };
    left -= run.text.length;
  }
  return undefined;
}

const lengthOf = (line: LaidLine) =>
  line.runs.reduce((n, r) => n + r.text.length, 0);

// Where the words chosen from one point to another stand. They begin at
// the first character and end at the last, so a mark around the whole
// of them is left out and one that begins among them is in. Nothing
// where either point is in a line whose words were not found: the rest
// alone would be other words than those chosen.
export function stretchOf(
  lines: LaidLine[],
  from: Spot,
  to: Spot,
): Stretch | undefined {
  const first = lines.findIndex((l) => l.block.id === from.block);
  let last = lines.findIndex((l) => l.block.id === to.block);
  if (first < 0 || last < first) return undefined;
  let until = to.at;
  // Words chosen down to the start of a line hold nothing of it.
  while (until === 0 && last > first) {
    last--;
    until = lengthOf(lines[last]);
    if (lines[last].lost) break;
  }
  if (lines[first].lost || lines[last].lost) return undefined;
  if (from.at > lengthOf(lines[first]) || until > lengthOf(lines[last]))
    return undefined;
  const head = runAt(lines[first], from.at);
  const tail = runAt(lines[last], until - 1);
  const start = head
    ? lines[first].at +
      head.run.at +
      (head.run.end === undefined ? head.left : 0)
    : lines[first].end;
  const end = tail
    ? lines[last].at + (tail.run.end ?? tail.run.at + tail.left + 1)
    : lines[last].at;
  return start < end ? { start, end } : undefined;
}

// Some of the characters of a line.
export interface Drawn {
  block: string;
  from: number;
  to: number;
}

// The characters drawn for a stretch of the body, line by line.
export function drawnOf(lines: LaidLine[], { start, end }: Stretch): Drawn[] {
  return lines.flatMap((line) => {
    if (line.end <= start || line.at >= end) return [];
    let from: number | undefined;
    let to = 0;
    let before = 0;
    for (const run of line.runs) {
      const at = line.at + run.at;
      const length = run.text.length;
      const whole = run.end !== undefined;
      const stop = whole ? line.at + run.end! : at + length;
      if (at < end && stop > start) {
        from ??= before + (whole ? 0 : Math.max(start - at, 0));
        to = before + (whole ? length : Math.min(end - at, length));
      }
      before += length;
    }
    return from === undefined ? [] : [{ block: line.block.id, from, to }];
  });
}

// Follows stretches of one text into another it was changed to, by what
// the two both begin and end with. A stretch holds to its first and last
// characters, so what is typed at either edge stays out of it; one with
// nothing left of it is undefined.
export function carry(
  was: string,
  now: string,
): (stretch: Stretch) => Stretch | undefined {
  if (was === now) return (stretch) => stretch;
  const least = Math.min(was.length, now.length);
  let head = 0;
  while (head < least && was[head] === now[head]) head++;
  let tail = 0;
  while (
    tail < least - head &&
    was[was.length - 1 - tail] === now[now.length - 1 - tail]
  )
    tail++;
  const from = was.length - tail;
  const moved = now.length - was.length;
  return ({ start, end }) => {
    const s = start >= from ? start + moved : Math.min(start, head);
    const e = end <= head ? end : Math.max(end, from) + moved;
    return s < e && now.slice(s, e).trim() !== ""
      ? { start: s, end: e }
      : undefined;
  };
}

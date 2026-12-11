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

// The changes that turn before into after, one for each run of lines
// that differs, so edits far apart stay apart. Their spans are in
// before, in order, and none touch.
export function changesBetween(before: string, after: string): TextChange[] {
  const a = linesOf(before);
  const b = linesOf(after);
  // Past this many cells the lines are not compared one by one.
  if (a.length * b.length > LINE_CELLS) {
    const whole = changeBetween(before, after);
    return whole.start === whole.end && !whole.inserted ? [] : [whole];
  }
  // same[i][j] is how many lines a[i..] and b[j..] share, in order.
  const same = Array.from({ length: a.length + 1 }, () =>
    new Array<number>(b.length + 1).fill(0),
  );
  for (let i = a.length - 1; i >= 0; i--)
    for (let j = b.length - 1; j >= 0; j--)
      same[i][j] =
        a[i] === b[j]
          ? same[i + 1][j + 1] + 1
          : Math.max(same[i + 1][j], same[i][j + 1]);

  const offsets = (lines: string[]) => {
    const at = [0];
    for (const line of lines) at.push(at[at.length - 1] + line.length);
    return at;
  };
  const from = offsets(a);
  const into = offsets(b);
  const changes: TextChange[] = [];
  let i = 0;
  let j = 0;
  while (i < a.length || j < b.length) {
    if (i < a.length && j < b.length && a[i] === b[j]) {
      i++;
      j++;
      continue;
    }
    const [i0, j0] = [i, j];
    while (
      (i < a.length || j < b.length) &&
      !(i < a.length && j < b.length && a[i] === b[j])
    ) {
      if (j >= b.length || (i < a.length && same[i + 1][j] >= same[i][j + 1]))
        i++;
      else j++;
    }
    const was = before.slice(from[i0], from[i]);
    const now = after.slice(into[j0], into[j]);
    const inner = changeBetween(was, now);
    changes.push({
      start: from[i0] + inner.start,
      end: from[i0] + inner.end,
      inserted: inner.inserted,
    });
  }
  return changes.filter((c) => c.start !== c.end || c.inserted);
}

const LINE_CELLS = 4_000_000;

// The lines of text, each with the line break that ends it.
const linesOf = (text: string) => text.match(/[^\n]*\n|[^\n]+$/g) ?? [];

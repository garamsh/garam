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
// before, in order, and none touch. Lines both texts keep at either end
// are set aside first; where what is left is still more than LINE_CELLS
// to compare, it is one change.
export function changesBetween(before: string, after: string): TextChange[] {
  const a = linesOf(before);
  const b = linesOf(after);
  let head = 0;
  while (head < a.length && head < b.length && a[head] === b[head]) head++;
  let tail = 0;
  while (
    tail < a.length - head &&
    tail < b.length - head &&
    a[a.length - 1 - tail] === b[b.length - 1 - tail]
  )
    tail++;
  const from = offsets(a);
  const into = offsets(b);
  const mid = (lines: string[], at: number[], text: string) =>
    text.slice(at[head], at[lines.length - tail]);
  const was = mid(a, from, before);
  const now = mid(b, into, after);
  const ma = a.slice(head, a.length - tail);
  const mb = b.slice(head, b.length - tail);
  const whole = () => {
    const c = changeBetween(was, now);
    return c.start === c.end && !c.inserted ? [] : [c];
  };
  const shifted = (c: TextChange): TextChange => ({
    start: c.start + from[head],
    end: c.end + from[head],
    inserted: c.inserted,
  });
  if (ma.length * mb.length > LINE_CELLS) return whole().map(shifted);

  // same[i * width + j] is how many lines ma[i..] and mb[j..] share, in
  // order.
  const width = mb.length + 1;
  const same = new Uint32Array((ma.length + 1) * width);
  for (let i = ma.length - 1; i >= 0; i--)
    for (let j = mb.length - 1; j >= 0; j--)
      same[i * width + j] =
        ma[i] === mb[j]
          ? same[(i + 1) * width + j + 1] + 1
          : Math.max(same[(i + 1) * width + j], same[i * width + j + 1]);

  const fromMid = offsets(ma);
  const intoMid = offsets(mb);
  const changes: TextChange[] = [];
  let i = 0;
  let j = 0;
  const equal = () => i < ma.length && j < mb.length && ma[i] === mb[j];
  while (i < ma.length || j < mb.length) {
    if (equal()) {
      i++;
      j++;
      continue;
    }
    const [i0, j0] = [i, j];
    while ((i < ma.length || j < mb.length) && !equal()) {
      if (
        j >= mb.length ||
        (i < ma.length && same[(i + 1) * width + j] >= same[i * width + j + 1])
      )
        i++;
      else j++;
    }
    const inner = changeBetween(
      was.slice(fromMid[i0], fromMid[i]),
      now.slice(intoMid[j0], intoMid[j]),
    );
    changes.push(
      shifted({
        start: fromMid[i0] + inner.start,
        end: fromMid[i0] + inner.end,
        inserted: inner.inserted,
      }),
    );
  }
  return changes.filter((c) => c.start !== c.end || c.inserted);
}

// Past this many pairs of lines, the lines are not compared one by one.
const LINE_CELLS = 250_000;

// Where each line starts, and where the text ends.
const offsets = (lines: string[]) => {
  const at = [0];
  for (const line of lines) at.push(at[at.length - 1] + line.length);
  return at;
};

// The lines of text, each with the line break that ends it.
const linesOf = (text: string) => text.match(/[^\n]*\n|[^\n]+$/g) ?? [];

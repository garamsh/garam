export interface DiffLine {
  mark: " " | "+" | "-";
  line: string;
}

// Above this many pairs of lines the changed middle is not matched up:
// it is told as all taken out and all added.
const MOST = 4_000_000;

// The lines of two texts as one, what only the first has marked "-" and
// what only the second has "+".
export function lineDiff(before: string, after: string): DiffLine[] {
  const a = before === "" ? [] : before.split("\n");
  const b = after === "" ? [] : after.split("\n");
  let head = 0;
  while (head < a.length && head < b.length && a[head] === b[head]) head++;
  let tail = 0;
  while (
    tail < a.length - head &&
    tail < b.length - head &&
    a[a.length - 1 - tail] === b[b.length - 1 - tail]
  )
    tail++;
  const from = a.slice(head, a.length - tail);
  const to = b.slice(head, b.length - tail);
  const same = (line: string): DiffLine => ({ mark: " ", line });
  return [
    ...a.slice(0, head).map(same),
    ...middle(from, to),
    ...a.slice(a.length - tail).map(same),
  ];
}

function middle(a: string[], b: string[]): DiffLine[] {
  const out = (line: string): DiffLine => ({ mark: "-", line });
  const into = (line: string): DiffLine => ({ mark: "+", line });
  if (a.length * b.length > MOST) return [...a.map(out), ...b.map(into)];
  // The longest run of lines both have from each pair of places on.
  const width = b.length + 1;
  const common = new Uint32Array((a.length + 1) * width);
  for (let i = a.length - 1; i >= 0; i--)
    for (let j = b.length - 1; j >= 0; j--)
      common[i * width + j] =
        a[i] === b[j]
          ? common[(i + 1) * width + j + 1] + 1
          : Math.max(common[(i + 1) * width + j], common[i * width + j + 1]);
  const lines: DiffLine[] = [];
  let i = 0;
  let j = 0;
  while (i < a.length && j < b.length)
    if (a[i] === b[j]) {
      lines.push({ mark: " ", line: a[i] });
      i++;
      j++;
    } else if (common[(i + 1) * width + j] >= common[i * width + j + 1])
      lines.push(out(a[i++]));
    else lines.push(into(b[j++]));
  return [...lines, ...a.slice(i).map(out), ...b.slice(j).map(into)];
}

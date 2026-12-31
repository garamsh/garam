import { inlineIn, inlineOut } from "./inline";

// A table as the body holds it, in Markdown: a header row, a row of
// dashes that says how each column is aligned, and the rows, each a
// line of cells between pipes.

export type Table = { rows: string[][]; align: string[] };

// The cells of one row, as their Markdown: a pipe a backslash stands
// before is a cell's own.
function cellsOf(line: string): string[] | undefined {
  const row = line.replace(/\r$/, "").trim();
  if (!row.startsWith("|")) return undefined;
  const cells = row.slice(1).split(/(?<!\\)\|/);
  if (cells.length > 1 && cells.at(-1) === "") cells.pop();
  return cells.map((c) => c.trim().replace(/\\\|/g, "|"));
}

const DASHES = /^(:?)-+(:?)$/;

function alignOf(line: string): string[] | undefined {
  const cells = cellsOf(line);
  const marks = cells?.map((c) => DASHES.exec(c));
  if (!marks?.every((m) => m !== null)) return undefined;
  return marks.map(([, left, right]) =>
    left && right ? ":-:" : left ? ":--" : right ? "--:" : "",
  );
}

// The table that starts at a line, and how many lines it takes. A row
// with more cells than the header ends it: taking it would drop words.
export function tableAt(
  lines: string[],
  at: number,
): (Table & { length: number }) | undefined {
  const head = cellsOf(lines[at]);
  const align = at + 1 < lines.length ? alignOf(lines[at + 1]) : undefined;
  if (!head || !align || align.length !== head.length) return undefined;
  const rows = [head];
  let next = at + 2;
  for (; next < lines.length; next++) {
    const cells = cellsOf(lines[next]);
    if (!cells || cells.length > head.length) break;
    rows.push(head.map((_, i) => cells[i] ?? ""));
  }
  return {
    rows: rows.map((r) => r.map(inlineIn)),
    align,
    length: next - at,
  };
}

const cellOut = (html: string) =>
  inlineOut(html)
    .replace(/\s*\n\s*/g, " ")
    .replace(/\|/g, "\\|")
    .trim();

const rowOut = (cells: string[]) => `| ${cells.join(" | ")} |`;

// A table's Markdown. A row that says what it said as it was read is
// written as it was, so a change to one cell leaves the other lines.
export function tableOut(
  { rows, align }: { rows: string[][]; align?: string[] },
  was = "",
): string {
  const old = was ? was.split("\n") : [];
  const dashes = rows[0].map((_, i) => align?.[i] || "---");
  const kept = old[1] && alignOf(old[1]);
  return rows
    .flatMap((cells, i) => {
      const out = cells.map(cellOut);
      const line = old[i === 0 ? 0 : i + 1];
      const same =
        line !== undefined &&
        cellsOf(line)?.length === out.length &&
        cellsOf(line)!.every((c, j) => cellOut(inlineIn(c)) === out[j]);
      const row = same ? line : rowOut(out);
      if (i > 0) return [row];
      const keptDashes =
        kept &&
        kept.join() === dashes.map((d) => (d === "---" ? "" : d)).join();
      return [row, keptDashes ? old[1] : rowOut(dashes)];
    })
    .join("\n");
}

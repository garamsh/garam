// The marks of a page's layout (ADR-0437): two or three columns, and
// the place of the pages inside. The body stays one list of lines: a
// group of columns is an opening mark, the columns' lines with a mark
// between each two, and a closing mark. Every change of layout here
// moves the line taken and adds or removes marks around the rest.
import type { Block, BlockType } from "../port/model";
import { block } from "./blocks";

export type Mark = "columns" | "column" | "columnsEnd";

export const MARKS: Record<Mark, string> = {
  columns: "<!-- columns -->",
  column: "<!-- column -->",
  columnsEnd: "<!-- /columns -->",
};

// Places the pages inside the page: a line that is drawn, unlike a
// group's marks, and stands outside columns.
export const COLLECTION = "<!-- collection -->";

export const markOf = (line: string): Mark | undefined =>
  (Object.keys(MARKS) as Mark[]).find((m) => MARKS[m] === line.trimEnd());

export const isMark = (type: BlockType): type is Mark => type in MARKS;

// The most columns a group holds.
export const MOST = 3;

// Where a group's marks stand among the lines.
export interface Group {
  open: number;
  seps: number[];
  close: number;
}

export function groupsOf(blocks: Block[]): Group[] {
  const groups: Group[] = [];
  let open = -1;
  let seps: number[] = [];
  blocks.forEach((b, i) => {
    if (b.type === "columns") {
      open = i;
      seps = [];
    } else if (open >= 0 && b.type === "column") seps.push(i);
    else if (open >= 0 && b.type === "columnsEnd") {
      if (seps.length && seps.length < MOST)
        groups.push({ open, seps, close: i });
      open = -1;
    }
  });
  return groups;
}

const marksOf = (g: Group) => [g.open, ...g.seps, g.close];

// The line that places the pages inside: the first such line outside
// columns.
export function collectionOf(blocks: Block[]): Block | undefined {
  const groups = groupsOf(blocks);
  return blocks.find(
    (b, i) =>
      b.type === "collection" && !groups.some((g) => g.open < i && i < g.close),
  );
}

// The marks that are part of no group, and every place for the pages
// inside but the one, each drawn as the line it is.
export function strayMarks(blocks: Block[]): Set<string> {
  const held = new Set(groupsOf(blocks).flatMap(marksOf));
  const placed = collectionOf(blocks);
  return new Set(
    blocks
      .filter((b, i) =>
        b.type === "collection" ? b !== placed : isMark(b.type) && !held.has(i),
      )
      .map((b) => b.id),
  );
}

export const columnsOf = (blocks: Block[], g: Group): Block[][] => {
  const at = marksOf(g);
  return at.slice(1).map((end, k) => blocks.slice(at[k] + 1, end));
};

const groupAt = (blocks: Block[], i: number) =>
  groupsOf(blocks).find((g) => g.open < i && i < g.close);

// The column a line stands in, of how many; undefined outside them.
export function columnOf(blocks: Block[], id: string) {
  const i = blocks.findIndex((b) => b.id === id);
  const g = groupAt(blocks, i);
  if (!g) return;
  return { at: g.seps.filter((s) => s < i).length, of: g.seps.length + 1 };
}

const isLayout = (type: BlockType) => type === "collection" || isMark(type);

// Two spaces before a line's end would take the mark into the line.
const unbroken = (b: Block): Block => {
  const spaces = /(?:[^\S\n]|&nbsp;){2,}$/;
  const source = b.source?.markdown.replace(/[^\S\r\n]{2,}(?=\r?$)/, "");
  if (source === b.source?.markdown && !spaces.test(b.text)) return b;
  return {
    ...b,
    text: b.text.replace(spaces, ""),
    ...(b.source && { source: { ...b.source, markdown: source! } }),
  };
};

// A mark that is part of no group is drawn and written on as a line of
// its own words. The mark each such line stands for is kept, so that a
// change that leaves the line alone still finds it.
const lineOf = new WeakMap<Block, Block>();
const markedBy = new WeakMap<Block, Block>();
const read = new WeakMap<Block[], Block[]>();

function asLine(b: Block): Block {
  let line = lineOf.get(b);
  if (!line) {
    const text = (b.type === "collection" ? COLLECTION : MARKS[b.type as Mark])
      .replace(/</g, "&lt;")
      .replace(/>/g, "&gt;");
    line = { ...b, type: "p", text, source: undefined };
    lineOf.set(b, line);
    markedBy.set(line, b);
  }
  return line;
}

// The lines a screen draws and writes on.
export function drawnLines(blocks: Block[]): Block[] {
  let lines = read.get(blocks);
  if (!lines) {
    const stray = strayMarks(blocks);
    lines = stray.size
      ? blocks.map((b) => (stray.has(b.id) ? asLine(b) : b))
      : blocks;
    read.set(blocks, lines);
  }
  return lines;
}

const marked = (b: Block) => markedBy.get(b) ?? b;

// A person's change to drawn lines, as it is kept: the one place where
// marks that are part of no group leave the body.
export const settle = (before: Block[], after: Block[]) =>
  tidy(before.map(marked), after.map(marked));

// The lines as a person's change leaves them: a column whose last line
// left goes, a group left with one column loses its marks, and so does
// every mark that is part of no group. The same list where nothing is
// to be done.
function tidy(before: Block[], after: Block[]): Block[] {
  // Two marks that were already together hold a column that was empty
  // before this change, which did not take its last line.
  const together = new Set(
    before.slice(1).map((b, i) => `${before[i].id} ${b.id}`),
  );
  let next = after;
  for (const g of groupsOf(after).toReversed()) {
    const at = marksOf(g);
    const columns = columnsOf(after, g);
    const kept = columns.filter(
      (lines, k) =>
        lines.length ||
        together.has(`${after[at[k]].id} ${after[at[k + 1]].id}`),
    );
    if (kept.length === columns.length) continue;
    const lines =
      kept.length < 2
        ? kept.flat()
        : [
            after[g.open],
            ...kept.flatMap((column, k) =>
              k ? [after[g.seps[k - 1]], ...column] : column,
            ),
            after[g.close],
          ];
    next = [...next.slice(0, g.open), ...lines, ...next.slice(g.close + 1)];
  }
  const stray = strayMarks(next);
  if (stray.size) next = next.filter((b) => !stray.has(b.id));
  const clean = next.map((b, i) => {
    const under = next[i + 1];
    return under &&
      isLayout(under.type) &&
      !isLayout(b.type) &&
      !together.has(`${b.id} ${under.id}`)
      ? unbroken(b)
      : b;
  });
  return clean.every((b, i) => b === next[i]) ? next : clean;
}

// Whether two lists read as the same page: a mark is told by its kind.
const sameShape = (a: Block[], b: Block[]) => {
  const key = (x: Block) => (isMark(x.type) ? x.type : x.id);
  return a.length === b.length && a.every((x, i) => key(x) === key(b[i]));
};

// The line put to the left or right of another: a group around the two,
// or one column more in the group the other stands in. Null where there
// is no room for one, or where nothing would change.
export function beside(
  blocks: Block[],
  id: string,
  near: string,
  side: "left" | "right",
  by: string,
): Block[] | null {
  const moving = blocks.find((b) => b.id === id);
  if (!moving || id === near || isLayout(moving.type)) return null;
  const rest = tidy(
    blocks,
    blocks.filter((b) => b !== moving),
  );
  const at = rest.findIndex((b) => b.id === near);
  if (at < 0 || isLayout(rest[at].type)) return null;
  const next = [...rest];
  const g = groupAt(rest, at);
  if (!g) {
    const pair = side === "left" ? [moving, rest[at]] : [rest[at], moving];
    next.splice(
      at,
      1,
      block("columns", by),
      pair[0],
      block("column", by),
      pair[1],
      block("columnsEnd", by),
    );
  } else {
    if (g.seps.length + 1 >= MOST) return null;
    const marks = marksOf(g);
    const k = g.seps.filter((s) => s < at).length;
    if (side === "left")
      next.splice(marks[k] + 1, 0, moving, block("column", by));
    else next.splice(marks[k + 1], 0, block("column", by), moving);
  }
  const made = tidy(blocks, next);
  return sameShape(made, blocks) ? null : made;
}

// The line put at the end of the column before or after its own.
export function toColumn(
  blocks: Block[],
  id: string,
  by: -1 | 1,
): Block[] | null {
  const i = blocks.findIndex((b) => b.id === id);
  const g = groupAt(blocks, i);
  if (!g) return null;
  const marks = marksOf(g);
  const k = g.seps.filter((s) => s < i).length + by;
  if (k < 0 || k > g.seps.length) return null;
  const end = blocks[marks[k + 1]];
  const next = blocks.filter((b) => b.id !== id);
  next.splice(next.indexOf(end), 0, blocks[i]);
  return tidy(blocks, next);
}

// Empty columns made where a line stands: in its place where it says
// nothing, else under it, with a line to go on in after them.
export function addColumns(
  blocks: Block[],
  id: string,
  count: number,
  by: string,
): { blocks: Block[]; first: string } {
  const at = blocks.findIndex((b) => b.id === id);
  const here = blocks[at];
  const lines = Array.from({ length: count }, () => block("p", by));
  const group = [
    block("columns", by),
    ...lines.flatMap((line, k) => (k ? [block("column", by), line] : [line])),
    block("columnsEnd", by),
  ];
  const empty = here.type === "p" && !here.text.replace(/<br>/g, "");
  const next = [...blocks];
  next.splice(empty ? at : at + 1, empty ? 1 : 0, ...group);
  if (next.at(-1) === group.at(-1)) next.push(block("p", by));
  return { blocks: tidy(blocks, next), first: lines[0].id };
}

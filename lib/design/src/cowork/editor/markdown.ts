import { linkTo } from "../../lib/references";
import type { Block, BlockType } from "../port/model";
import { block } from "./blocks";
import { inlineIn, inlineOut } from "./inline";

// A page's body as the server keeps it: one Markdown text (garam-server
// ADR 0356 decision 8, a Y.Text). The editor's lines are a view of that
// text, and this file is the whole of the mapping. Who wrote a line has
// no place in it: that mark is the prototype's alone.
//
// A body read and written back is the same text: a line nobody changed
// is written as it was read, whatever it holds.

const LINE: [RegExp, BlockType, ((m: RegExpMatchArray) => Partial<Block>)?][] =
  [
    [/^###\s([^]*)$/, "h3"],
    [/^##\s([^]*)$/, "h2"],
    [/^#\s([^]*)$/, "h1"],
    [/^-\s\[( |x)\]\s([^]*)$/, "todo", (m) => ({ checked: m[1] === "x" })],
    [/^[-*]\s([^]*)$/, "bullet"],
    [/^\d+[.)]\s([^]*)$/, "number"],
    [/^>\s([^]*)$/, "quote"],
  ];

type Said = Pick<Block, "type" | "text" | "checked" | "ref">;

// What one line of the body, or one with line breaks in it, says.
function readLine(markdown: string): Said {
  const line = markdown.replace(/\r/g, "");
  if (/^---+$/.test(line.trim())) return { type: "divider", text: "" };
  const page = /^\[[^[\]\n]*\]\(node:([^()\s]+)\)$/.exec(line);
  if (page) return { type: "page", text: "", ref: page[1] };
  if (/^<!-- bot .*-->$/.test(line)) return { type: "hidden", text: "" };
  for (const [pattern, type, extra] of LINE) {
    const m = pattern.exec(line);
    if (m) return { type, text: inlineIn(m[m.length - 1]), ...extra?.(m) };
  }
  return { type: "p", text: inlineIn(line) };
}

// The kinds of line that go on after a line break. Two spaces before
// the end of a line are Markdown's break, and the next one is the same
// line's.
const BREAKS: BlockType[] = ["p", "bullet", "number", "todo", "quote"];
const breaksOff = (line: string) => /\S.* {2}\r?$/.test(line);
const goesOn = (line: string) =>
  line.trim() !== "" && ["p", "page"].includes(readLine(line).type);

export function fromMarkdown(markdown: string, by: string): Block[] {
  const lines = markdown.split("\n");
  const out: Block[] = [];
  let place = 0;
  for (let i = 0; i < lines.length; i++) {
    let source = lines[i];
    let said = readLine(source);
    if (BREAKS.includes(said.type)) {
      while (
        breaksOff(lines[i]) &&
        i + 1 < lines.length &&
        goesOn(lines[i + 1])
      )
        source += `\n${lines[++i]}`;
      if (source.includes("\n")) said = readLine(source);
    }
    place = said.type === "number" ? place + 1 : 0;
    const { type, text, ...extra } = said;
    out.push(
      block(type, by, text, { ...extra, source: { markdown: source, place } }),
    );
  }
  return out;
}

const saysSame = (b: Block, said: Said) =>
  b.type === said.type &&
  b.text === said.text &&
  !!b.checked === !!said.checked &&
  b.ref === said.ref;

// A mark in the body is one line, and nothing in it ends it early.
const inComment = (text: string) =>
  text.replace(/\s+/g, " ").replace(/--+>/g, "→");

function writeLine(
  b: Block,
  place: number,
  title: (id: string) => string,
): string {
  if (
    b.source &&
    b.source.place === place &&
    saysSame(b, readLine(b.source.markdown))
  )
    return b.source.markdown;
  const words = inlineOut(b.text);
  // A break between words is Markdown's own; beside an empty line it
  // is a new line, as it is in a heading.
  const text = BREAKS.includes(b.type)
    ? words.replace(/(\S)[^\S\n]*\n(?=[^\S\n]*\S)/g, "$1  \n")
    : words;
  switch (b.type) {
    case "h1":
      return `# ${text}`;
    case "h2":
      return `## ${text}`;
    case "h3":
      return `### ${text}`;
    case "bullet":
      return `- ${text}`;
    case "number":
      return `${place}. ${text}`;
    case "todo":
      return `- [${b.checked ? "x" : " "}] ${text}`;
    case "quote":
      return `> ${text}`;
    case "divider":
      return "---";
    case "page":
      return linkTo(title(b.ref ?? ""), b.ref ?? "");
    case "bot":
      return `<!-- bot ${inComment(`${b.bot?.who}: ${b.bot?.ask}`)} -->`;
    case "canvas":
      return `<!-- canvas ${b.strokes?.length ?? 0} strokes -->`;
    case "table":
      return (b.rows ?? [])
        .flatMap((r, i) => [
          `| ${r.join(" | ")} |`,
          ...(i === 0 ? [`|${r.map(() => " --- |").join("")}`] : []),
        ])
        .join("\n");
    case "file":
      return `[${b.file?.name ?? ""}](file:${b.id})`;
    case "hidden":
      return b.source?.markdown ?? "";
    default:
      return text;
  }
}

function writeLines(blocks: Block[], title: (id: string) => string): string[] {
  let place = 0;
  return blocks.map((b) => {
    place = b.type === "number" ? place + 1 : 0;
    return writeLine(b, place, title);
  });
}

export const toMarkdown = (
  blocks: Block[],
  title: (id: string) => string,
): string => writeLines(blocks, title).join("\n");

// The pairs of a longest run of lines two texts have in common, in
// order. Past a size where that costs too much, the first match after
// the last one is taken instead.
const LARGE = 4_000_000;
function commonLines(a: string[], b: string[]): Map<number, number> {
  const pairs = new Map<number, number>();
  let start = 0;
  let endA = a.length;
  let endB = b.length;
  while (start < endA && start < endB && a[start] === b[start])
    pairs.set(start, start++);
  while (endA > start && endB > start && a[endA - 1] === b[endB - 1])
    pairs.set(--endA, --endB);
  const n = endA - start;
  const m = endB - start;
  if (n * m > LARGE) {
    let from = start;
    for (let i = start; i < endA; i++) {
      const at = b.indexOf(a[i], from);
      if (at < 0 || at >= endB) continue;
      pairs.set(i, at);
      from = at + 1;
    }
    return pairs;
  }
  const length = Array.from({ length: n + 1 }, () => new Uint32Array(m + 1));
  for (let i = n - 1; i >= 0; i--)
    for (let j = m - 1; j >= 0; j--)
      length[i][j] =
        a[start + i] === b[start + j]
          ? length[i + 1][j + 1] + 1
          : Math.max(length[i + 1][j], length[i][j + 1]);
  for (let i = 0, j = 0; i < n && j < m;) {
    if (a[start + i] === b[start + j]) pairs.set(start + i++, start + j++);
    else if (length[i + 1][j] >= length[i][j + 1]) i++;
    else j++;
  }
  return pairs;
}

// How much of the shorter of two lines the other begins and ends with,
// their Markdown markers left out: from 0 to 1.
const MARKER = /^(#{1,3}|[-*]( \[[ x]\])?|\d+[.)]|>)\s/;
function likeness(one: string, other: string): number {
  const a = one.replace(MARKER, "");
  const b = other.replace(MARKER, "");
  const least = Math.min(a.length, b.length);
  if (!least) return a === b ? 1 : 0;
  let head = 0;
  while (head < least && a[head] === b[head]) head++;
  let tail = 0;
  while (
    tail < least - head &&
    a[a.length - 1 - tail] === b[b.length - 1 - tail]
  )
    tail++;
  return (head + tail) / least;
}
const ALIKE = 0.5;

// A body read again over the lines held of it. A line that stands as it
// was keeps its block whole, one changed where it stood keeps its ID,
// and any other is new: a line put in is never taken for the one it
// pushed down, so two writers' changes can be told apart by ID.
export function rereadMarkdown(
  markdown: string,
  held: Block[],
  title: (id: string) => string,
  by: string,
): Block[] {
  const bare = (line: string) => line.replace(/\r$/, "");
  const written = writeLines(held, title);
  const heldLines = written.map((w) => w.split("\n").map(bare));
  const read = fromMarkdown(markdown, by);
  const readLines = read.map((b) => b.source!.markdown.split("\n").map(bare));
  const pairs = commonLines(heldLines.flat(), readLines.flat());

  // The block that begins at each line of the text as it is now.
  const starts = new Map<number, number>();
  let line = 0;
  readLines.forEach((l, i) => {
    starts.set(line, i);
    line += l.length;
  });
  starts.set(line, read.length);

  // Where a held block stands whole, by the first block it covers.
  const stays = new Map<number, { of: number; to: number }>();
  let first = 0;
  heldLines.forEach((l, of) => {
    const at = pairs.get(first);
    const whole =
      at !== undefined && l.every((_, k) => pairs.get(first + k) === at + k);
    first += l.length;
    if (!whole) return;
    const from = starts.get(at);
    const to = starts.get(at + l.length);
    if (from !== undefined && to !== undefined) stays.set(from, { of, to });
  });

  const out: Block[] = [];
  let next = 0;
  // Gives the changed lines before a line that stayed the IDs of the
  // held ones there, each to the first it is like.
  const settle = (made: Block[], until: number) => {
    for (const b of made) {
      let found = -1;
      for (let k = next; k < until && found < 0; k++)
        if (likeness(written[k], b.source!.markdown) >= ALIKE) found = k;
      if (found >= 0) next = found + 1;
      out.push(found >= 0 ? { ...b, id: held[found].id } : b);
    }
    next = until + 1;
  };
  let gap: Block[] = [];
  for (let i = 0; i < read.length;) {
    const stay = stays.get(i);
    if (!stay) {
      gap.push(read[i++]);
      continue;
    }
    settle(gap, stay.of);
    gap = [];
    out.push(held[stay.of]);
    i = stay.to;
  }
  settle(gap, held.length);
  return out;
}

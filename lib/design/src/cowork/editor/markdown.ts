import { linkTo } from "../../lib/references";
import type { Block, BlockType } from "../port/model";
import { block, plain } from "./blocks";
import { inlineIn, inlineOut, type Run, runsIn } from "./inline";
import { COLLECTION, markOf, MARKS } from "./columns";
import { tableAt, tableOut } from "./table";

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
    [/^>\s\[!note\](?:\s|$)([^]*)$/, "note"],
    [/^>\s([^]*)$/, "quote"],
  ];

type Said = Pick<
  Block,
  "type" | "text" | "checked" | "ref" | "file" | "rows" | "align"
>;

// What one line of the body, one with line breaks in it, or the lines
// of a table say.
function readLine(markdown: string): Said {
  const line = markdown.replace(/\r/g, "");
  if (line.startsWith("|")) {
    const lines = line.split("\n");
    const table = tableAt(lines, 0);
    if (table?.length === lines.length) {
      const { rows, align } = table;
      return { type: "table", text: "", rows, align };
    }
  }
  if (/^---+$/.test(line.trim())) return { type: "divider", text: "" };
  const page = /^\[[^[\]\n]*\]\(node:([^()\s]+)\)$/.exec(line);
  if (page) return { type: "page", text: "", ref: page[1] };
  const file = /^\[([^[\]\n]*)\]\(file:(pc:)?[^()\s]+\)$/.exec(line);
  if (file)
    return {
      type: "file",
      text: "",
      file: { name: file[1], ...(file[2] && { onPC: true }) },
    };
  const question = /^\[\]\(question:([^()\s]+)\)$/.exec(line);
  if (question) return { type: "question", text: "", ref: question[1] };
  const task = /^\[\]\(task:([^()\s]+)\)$/.exec(line);
  if (task) return { type: "task", text: "", ref: task[1] };
  if (/^<!-- bot .*-->$/.test(line)) return { type: "hidden", text: "" };
  const mark = markOf(line);
  if (mark) return { type: mark, text: "" };
  if (line.trimEnd() === COLLECTION) return { type: "collection", text: "" };
  for (const [pattern, type, extra] of LINE) {
    const m = pattern.exec(line);
    if (m) return { type, text: inlineIn(m[m.length - 1]), ...extra?.(m) };
  }
  return { type: "p", text: inlineIn(line) };
}

// The kinds of line that go on after a line break. Two spaces before
// the end of a line are Markdown's break, and the next one is the same
// line's.
const BREAKS: BlockType[] = ["p", "bullet", "number", "todo", "quote", "note"];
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
    const table = tableAt(lines, i);
    if (table) {
      source = lines.slice(i, i + table.length).join("\n");
      i += table.length - 1;
      said = readLine(source);
    } else if (BREAKS.includes(said.type)) {
      while (
        breaksOff(lines[i]) &&
        i + 1 < lines.length &&
        goesOn(lines[i + 1]) &&
        !tableAt(lines, i + 1)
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
  b.ref === said.ref &&
  b.file?.name === said.file?.name &&
  JSON.stringify([b.rows, b.align]) === JSON.stringify([said.rows, said.align]);

// A mark in the body is one line, and nothing in it ends it early.
const inComment = (text: string) =>
  text.replace(/\s+/g, " ").replace(/--+>/g, "→");

// A line as it is written: as it was read where it says the same, but
// for a task's, whose title leaves the body the next time it is written.
function writeLine(
  b: Block,
  place: number,
  title: (id: string) => string,
): string {
  if (
    b.source &&
    !(b.task && !b.source.markdown.startsWith("[](")) &&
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
    case "note":
      return `> [!note] ${text}`;
    case "columns":
    case "column":
    case "columnsEnd":
      return MARKS[b.type];
    case "collection":
      return COLLECTION;
    case "divider":
      return "---";
    case "page":
      return linkTo(b.task ? "" : title(b.ref ?? ""), b.ref ?? "");
    case "question":
      return `[](question:${b.ref ?? ""})`;
    case "task":
      return `[](task:${b.ref ?? ""})`;
    case "bot":
      return `<!-- bot ${inComment(`${b.bot?.who}: ${b.bot?.ask}`)} -->`;
    case "canvas":
      return `<!-- canvas ${b.strokes?.length ?? 0} strokes -->`;
    case "table":
      return b.rows?.length
        ? tableOut({ rows: b.rows, align: b.align }, b.source?.markdown)
        : "";
    // Neither is made here, so one is only ever written as it was read.
    case "file":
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

// A line of a page and where it stands in the body.
export interface LaidLine {
  block: Block;
  at: number;
  end: number;
  // What its drawn characters are in the body; none for a line that
  // draws no words of its own.
  runs: Run[];
  // Set where it draws words that were not found in the body.
  lost?: true;
}

// A space the browser keeps apart from its neighbour is a plain one in
// the body.
const spaced = (text: string) => text.replace(/\u00a0/g, " ");

// The runs of one line of the body, from the start of that line.
// Undefined where what is drawn is not found in it for certain.
function runsOf(b: Block, markdown: string): Run[] | undefined {
  // Where each character that is read stands: a return is not one.
  const read = [...markdown.matchAll(/[^\r]/g)].map((m) => m.index);
  const line = markdown.replace(/\r/g, "");
  const worded = b.type === "p" || LINE.some(([, type]) => type === b.type);
  const drawn = spaced(plain(b.text));
  if (!worded) return drawn ? undefined : [];
  const m = LINE.find(([, type]) => type === b.type)?.[0].exec(line);
  const words = spaced(m ? m[m.length - 1] : line);
  const from = line.length - words.length;
  let runs = runsIn(words);
  // A line typed here and not read since shows its marks as they were
  // typed: its characters are found in the Markdown one after another.
  if (runs.map((r) => r.text).join("") !== drawn) {
    const letters = drawn.split("");
    let next = 0;
    runs = [];
    for (const text of letters) {
      const at = words.indexOf(text, next);
      if (at < 0) return undefined;
      runs.push({ text, at });
      next = at + 1;
    }
    // Found from the end they are the same ones, or one of them may as
    // well be a letter of a mark. Of the spaces before a break, which are
    // more than are drawn, any one will do.
    let last = words.length;
    for (const { text, at } of runs.toReversed()) {
      last = words.lastIndexOf(text, last - 1);
      const between = words.slice(at, last + 1);
      if (last !== at && between.trim() !== "") return undefined;
    }
  }
  const place = (at: number) => read[from + at];
  return runs.map((r) => ({
    text: r.text,
    at: place(r.at),
    ...(r.end !== undefined && { end: place(r.end - 1) + 1 }),
  }));
}

// A line keeps its block until it is changed, and with every letter
// typed the runs of one line alone are others.
const known = new WeakMap<Block, { markdown: string; runs?: Run[] }>();
function heldRuns(b: Block, markdown: string): Run[] | undefined {
  const was = known.get(b);
  if (was?.markdown === markdown) return was.runs;
  const runs = runsOf(b, markdown);
  known.set(b, { markdown, runs });
  return runs;
}

// The body as toMarkdown writes it, with where each line stands in it.
export function layOut(
  blocks: Block[],
  title: (id: string) => string,
): { markdown: string; lines: LaidLine[] } {
  const written = writeLines(blocks, title);
  let at = 0;
  const lines = blocks.map((block, i) => {
    const runs = heldRuns(block, written[i]);
    const line: LaidLine = {
      block,
      at,
      end: at + written[i].length,
      runs: runs ?? [],
      ...(!runs && { lost: true }),
    };
    at = line.end + 1;
    return line;
  });
  return { markdown: written.join("\n"), lines };
}

export const toMarkdown = (
  blocks: Block[],
  title: (id: string) => string,
): string => writeLines(blocks, title).join("\n");

// The pairs of a longest run of lines two texts have in common, in
// order. Past a size where that costs too much, the first match after
// the last one is taken instead.
const LARGE = 4_000_000;
export function commonLines(a: string[], b: string[]): Map<number, number> {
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

// What a line says without the marker that makes its kind.
const MARKER = /^(#{1,3}|[-*]( \[[ x]\])?|\d+[.)]|>( \[!note\])?)\s/;
const unmarked = (line: string) => line.replace(MARKER, "").trim();

// How many characters two lines both begin and end with.
function shared(a: string, b: string): number {
  const least = Math.min(a.length, b.length);
  let head = 0;
  while (head < least && a[head] === b[head]) head++;
  let tail = 0;
  while (
    tail < least - head &&
    a[a.length - 1 - tail] === b[b.length - 1 - tail]
  )
    tail++;
  return head + tail;
}

// How much of both lines is shared for one to be the other changed, and
// how far ahead that is to be of any other line it may be instead.
const ALIKE = 0.5;
const AHEAD = 0.2;

// Which of the lines `now` is which of the lines `was`, where nothing
// but their place among others tells: first those that say the same
// under another marker, then between those the ones most alike, all in
// order. A line that could as well be another is left out: taken for
// the wrong one, it would be overwritten by a change to that one.
function sameLinesOf(was: string[], now: string[]): Map<number, number> {
  const old = was.map(unmarked);
  const made = now.map(unmarked);
  // Empty lines all say the same, so they say nothing.
  const pairs = commonLines(
    old.map((x, k) => x || `was ${k}\n`),
    made.map((x, j) => x || `now ${j}\n`),
  );
  const between = (from: number, to: number, first: number, end: number) => {
    if ((to - from) * (end - first) > LARGE) return;
    const alike: { k: number; j: number; score: number }[] = [];
    // The most any pair holds of the shorter line, by either line: what
    // another pair has to be ahead of.
    const best = new Map<string, { score: number; next: number }>();
    const note = (key: string, score: number) => {
      const b = best.get(key) ?? { score: 0, next: 0 };
      if (score > b.score) best.set(key, { score, next: b.score });
      else best.set(key, { score: b.score, next: Math.max(b.next, score) });
    };
    for (let k = from; k < to; k++)
      for (let j = first; j < end; j++) {
        const n = shared(old[k], made[j]);
        if (!n) continue;
        const part = n / Math.min(old[k].length, made[j].length);
        note(`k${k}`, part);
        note(`j${j}`, part);
        const score = (2 * n) / (old[k].length + made[j].length);
        if (score >= ALIKE) alike.push({ k, j, score });
      }
    alike.sort((a, b) => b.score - a.score);
    for (const { k, j, score } of alike) {
      const part =
        shared(old[k], made[j]) / Math.min(old[k].length, made[j].length);
      const rival = [`k${k}`, `j${j}`].some((key) => {
        const b = best.get(key)!;
        return score < (part === b.score ? b.next : b.score) + AHEAD;
      });
      const crosses = [...pairs].some(
        ([x, y]) => x === k || y === j || x < k !== y < j,
      );
      if (!rival && !crosses) pairs.set(k, j);
    }
  };
  const anchors = [...pairs].sort(([a], [b]) => a - b);
  let k = 0;
  let j = 0;
  for (const [x, y] of [...anchors, [was.length, now.length]]) {
    between(k, x, j, y);
    k = x + 1;
    j = y + 1;
  }
  return pairs;
}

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
  // held ones there that they are.
  const settle = (made: Block[], until: number) => {
    const pairs = sameLinesOf(
      written.slice(next, until),
      made.map((b) => b.source!.markdown),
    );
    const from = new Map([...pairs].map(([k, j]) => [j, held[next + k].id]));
    made.forEach((b, j) => {
      const id = from.get(j);
      out.push(id === undefined ? b : { ...b, id });
    });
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

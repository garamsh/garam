// Every way a drag changes what a page says: a line moved among the
// lines, and words moved or copied within and between them. Each
// answers the page as it then stands and writes nothing itself.
import { block, plain } from "../editor/blocks";
import { groupsOf } from "../editor/columns";
import { clean, escapeHtml, rangeOf } from "../editor/caret";
import { drawLine } from "../editor/safe-html";
import type { Block } from "../port/model";

export interface Words {
  title: string;
  blocks: Block[];
}

// A place in the words: a line by its ID, or the title (null).
export interface Spot {
  line: string | null;
  at: number;
}

export interface Span {
  line: string | null;
  start: number;
  end: number;
}

// The lines put above or below another one, in the order they stood in;
// null where that is where they stand already.
export function moveLines(
  blocks: Block[],
  ids: string[],
  near: string,
  after: boolean,
): Block[] | null {
  const moving = blocks.filter((b) => ids.includes(b.id));
  if (!moving.length || ids.includes(near)) return null;
  const rest = blocks.filter((b) => !moving.includes(b));
  let at = rest.findIndex((b) => b.id === near);
  if (at < 0) return null;
  // The place of the pages inside stands outside columns: let go among
  // them it lands above or below the whole group.
  const group =
    moving.some((b) => b.type === "collection") &&
    groupsOf(rest).find((g) => g.open < at && at < g.close);
  if (group) at = after ? group.close : group.open;
  rest.splice(at + (after ? 1 : 0), 0, ...moving);
  return rest.every((b, i) => b === blocks[i]) ? null : rest;
}

const drawn = (html: string) => {
  const el = document.createElement("div");
  drawLine(el, html);
  return el;
};

// Marks and links left around nothing.
const prune = (el: Element) => {
  for (const node of [...el.querySelectorAll("*")].reverse())
    if (node.tagName !== "BR" && !node.textContent) node.remove();
};

// A line's HTML without the characters from `start` to `end`, and those
// characters with every mark and link they stood in.
export function cutWords(html: string, start: number, end: number) {
  const el = drawn(html);
  const range = rangeOf(el, start, end);
  const common = range.commonAncestorContainer;
  let around = common instanceof Element ? common : common.parentElement;
  let taken: Node = range.extractContents();
  for (; around && around !== el; around = around.parentElement) {
    const shell = around.cloneNode(false);
    shell.appendChild(taken);
    taken = shell;
  }
  const holder = document.createElement("div");
  holder.appendChild(taken);
  prune(holder);
  prune(el);
  return { rest: clean(el.innerHTML), taken: holder.innerHTML };
}

const lengthOf = (node: Node) =>
  node instanceof Text ? node.length : node.childNodes.length;

// A line's HTML with `piece` written `at` characters into it. At the
// edge of a mark or a link it goes outside, so it takes neither on.
export function putWords(html: string, at: number, piece: string) {
  const el = drawn(html);
  const range = rangeOf(el, at, at);
  let node = range.startContainer;
  let offset = range.startOffset;
  while (node !== el && (offset === 0 || offset === lengthOf(node))) {
    const parent = node.parentNode!;
    const index = [...parent.childNodes].indexOf(node as ChildNode);
    offset = offset === 0 ? index : index + 1;
    node = parent;
  }
  range.setStart(node, offset);
  range.collapse(true);
  const made = drawn(piece);
  const words = document.createDocumentFragment();
  words.append(...made.childNodes);
  const link = (node instanceof Element ? node : node.parentElement)?.closest(
    "a",
  );
  // A link holds no link: the one it lands in is parted around it.
  if (link && words.querySelector("a")) {
    const tail = document.createRange();
    tail.selectNodeContents(link);
    tail.setStart(node, offset);
    const rest = link.cloneNode(false);
    rest.appendChild(tail.extractContents());
    link.after(words, rest);
  } else range.insertNode(words);
  el.normalize();
  prune(el);
  return el.innerHTML;
}

const htmlOf = (words: Words, line: string | null) =>
  line === null
    ? escapeHtml(words.title)
    : words.blocks.find((b) => b.id === line)?.text;

const written = (
  words: Words,
  line: string | null,
  html: string,
  by: string,
): Words =>
  line === null
    ? { ...words, title: plain(html) }
    : {
        ...words,
        blocks: words.blocks.map((b) =>
          b.id === line ? { ...b, text: html, by } : b,
        ),
      };

// Words of the page dragged to another place in it: gone from where
// they were unless copied, and written once where they were let go.
// Null where nothing changes.
export function moveWords(
  words: Words,
  from: Span,
  to: Spot,
  copy: boolean,
  by: string,
): { words: Words; end: number } | null {
  const source = htmlOf(words, from.line);
  if (source === undefined || from.end <= from.start) return null;
  const same = from.line === to.line;
  if (!copy && same && to.at >= from.start && to.at <= from.end) return null;
  const { rest, taken } = cutWords(source, from.start, from.end);
  const next = copy ? words : written(words, from.line, rest, by);
  const target = htmlOf(next, to.line);
  if (target === undefined) return null;
  const length = from.end - from.start;
  const at = !copy && same && to.at > from.end ? to.at - length : to.at;
  return {
    words: written(next, to.line, putWords(target, at, taken), by),
    end: at + length,
  };
}

// Text from outside the page: its first line is written where it was
// let go and the rest become lines after that one. A title takes them
// all.
export function dropText(
  words: Words,
  to: Spot,
  text: string,
  by: string,
): { words: Words; end: number } | null {
  const lines = text.replace(/\r/g, "").replace(/\n+$/, "").split("\n");
  const [first, ...rest] = to.line === null ? [lines.join(" ")] : lines;
  const target = htmlOf(words, to.line);
  if (target === undefined || !(first || rest.length)) return null;
  const next = written(
    words,
    to.line,
    putWords(target, to.at, escapeHtml(first)),
    by,
  );
  if (rest.length) {
    const blocks = [...next.blocks];
    blocks.splice(
      blocks.findIndex((b) => b.id === to.line) + 1,
      0,
      ...rest.map((line) => block("p", by, escapeHtml(line))),
    );
    return { words: { ...next, blocks }, end: to.at + first.length };
  }
  return { words: next, end: to.at + first.length };
}

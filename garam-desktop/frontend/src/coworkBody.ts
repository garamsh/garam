import { block } from "@garam/design/cowork/editor/blocks";
import { fromMarkdown, toMarkdown } from "@garam/design/cowork/editor/markdown";
import type { Block } from "@garam/design/cowork/port/model";

// A page's body is one Markdown text and the editor writes lines. A line
// keeps its ID from one reading to the next, so two writers' changes are
// told apart, and a line the person did not touch is written back as it
// was read, so what the editor does not draw is not lost.

export interface Line {
  block: Block;
  // The Markdown the line was read from, with the comment lines before
  // it, which the editor does not show.
  raw: string;
}

export interface Body {
  text: string;
  lines: Line[];
}

const COMMENT = /^<!--.*-->$/;

// What two readings of one line share.
const keyOf = (b: Block) =>
  JSON.stringify([b.type, b.text, !!b.checked, b.ref ?? ""]);

const untitled = () => "";

function parse(text: string, by: string): Line[] {
  const out: Line[] = [];
  let held: string[] = [];
  for (const raw of text.replace(/\r/g, "").split("\n")) {
    if (COMMENT.test(raw)) {
      held.push(raw);
      continue;
    }
    out.push({
      block: fromMarkdown(raw, by)[0],
      raw: [...held, raw].join("\n"),
    });
    held = [];
  }
  if (held.length) out.push({ block: block("p", by), raw: held.join("\n") });
  return out.length ? out : [{ block: block("p", by), raw: "" }];
}

// The longest run of lines both hold, as pairs of their places.
function common(was: Line[], now: Line[]): [number, number][] {
  const a = was.map((l) => keyOf(l.block));
  const b = now.map((l) => keyOf(l.block));
  const n = a.map(() => new Array<number>(b.length + 1).fill(0));
  n.push(new Array<number>(b.length + 1).fill(0));
  for (let i = a.length - 1; i >= 0; i--)
    for (let j = b.length - 1; j >= 0; j--)
      n[i][j] =
        a[i] === b[j]
          ? n[i + 1][j + 1] + 1
          : Math.max(n[i + 1][j], n[i][j + 1]);
  const pairs: [number, number][] = [];
  for (let i = 0, j = 0; i < a.length && j < b.length;) {
    if (a[i] === b[j]) pairs.push([i++, j++]);
    else if (n[i + 1][j] >= n[i][j + 1]) i++;
    else j++;
  }
  return pairs;
}

// Reads a body, giving each line the ID it had in `was`: an unchanged
// line keeps it, and a changed one takes the ID of the line it stands
// for between the same unchanged neighbours.
export function readBody(text: string, by: string, was?: Body): Body {
  if (was && was.text === text) return was;
  const lines = parse(text, by);
  if (!was) return { text, lines };
  let i = 0;
  let j = 0;
  for (const [a, b] of [
    ...common(was.lines, lines),
    [was.lines.length, lines.length],
  ]) {
    for (let k = 0; i + k < a && j + k < b; k++)
      lines[j + k].block = {
        ...lines[j + k].block,
        id: was.lines[i + k].block.id,
      };
    if (b < lines.length)
      lines[b].block = { ...lines[b].block, id: was.lines[a].block.id };
    i = a + 1;
    j = b + 1;
  }
  return { text, lines };
}

// The body the editor's lines make.
export function writeBody(
  blocks: Block[],
  was: Body | undefined,
  titleOf: (id: string) => string = untitled,
): Body {
  const read = new Map(was?.lines.map((l) => [l.block.id, l]));
  let number = 0;
  const lines = blocks.map((b): Line => {
    number = b.type === "number" ? number + 1 : 0;
    const before = read.get(b.id);
    if (before && keyOf(before.block) === keyOf(b))
      return { block: b, raw: before.raw };
    let raw = toMarkdown([b], titleOf);
    if (b.type === "number") raw = raw.replace(/^1\./, `${number}.`);
    return { block: b, raw };
  });
  return { text: lines.map((l) => l.raw).join("\n"), lines };
}

export const blocksOf = (body: Body) => body.lines.map((l) => l.block);

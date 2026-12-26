import { describe, expect, it } from "vitest";

import type { Block } from "../../port/model";
import { moveLines } from "../../blocks/move";
import {
  beside,
  collectionOf,
  drawnLines,
  settle,
  strayMarks,
} from "../columns";
import { fromMarkdown, rereadMarkdown, toMarkdown } from "../markdown";

const read = (body: string) => fromMarkdown(body, "me");
const body = (blocks: Block[]) => toMarkdown(blocks, () => "");
const lines = (...all: string[]) => all.join("\n");

const HERE = "<!-- collection -->";
const OPEN = "<!-- columns -->";
const NEXT = "<!-- column -->";
const END = "<!-- /columns -->";

const idOf = (blocks: Block[], markdown: string) =>
  blocks.find((b) => b.source?.markdown === markdown)!.id;

describe("the line that places the pages inside", () => {
  it("is read as their place and written back as it was", () => {
    const BODY = lines("a", `${HERE}  \r`, "b");
    const blocks = read(BODY);
    expect(collectionOf(blocks)?.id).toBe(blocks[1].id);
    expect(body(blocks)).toBe(BODY);
  });

  it("is the first outside columns, and every other is a line of its words", () => {
    const BODY = lines(OPEN, HERE, NEXT, "a", END, HERE, "b", HERE);
    const blocks = read(BODY);
    expect(collectionOf(blocks)?.id).toBe(blocks[5].id);
    expect([...strayMarks(blocks)]).toEqual([blocks[1].id, blocks[7].id]);
    expect(drawnLines(blocks).map((b) => b.type)).toEqual([
      "columns",
      "p",
      "column",
      "p",
      "columnsEnd",
      "collection",
      "p",
      "p",
    ]);
    expect(body(blocks)).toBe(BODY);
  });

  it("loses the others with a person's next change, and no words", () => {
    const blocks = drawnLines(read(lines(HERE, "a", HERE)));
    const next = settle(
      blocks,
      blocks.map((b) => (b.text === "a" ? { ...b, text: "a!" } : b)),
    );
    expect(body(next)).toBe(lines(HERE, "a!"));
  });

  it("is never part of the line above", () => {
    expect(read(lines("a  ", HERE)).map((b) => b.type)).toEqual([
      "p",
      "collection",
    ]);
    const blocks = read(lines(HERE, "a  "));
    const moved = moveLines(blocks, [blocks[0].id], blocks[1].id, true)!;
    expect(body(settle(blocks, moved))).toBe(lines("a", HERE));
  });

  it("is given no column, and none is made around it", () => {
    const blocks = read(lines("a", HERE));
    const [a, here] = blocks;
    expect(beside(blocks, here.id, a.id, "left", "me")).toBeNull();
    expect(beside(blocks, a.id, here.id, "right", "me")).toBeNull();
  });

  it("let go among columns lands above or below the group", () => {
    const BODY = lines(HERE, "top", OPEN, "a", NEXT, "b", END, "end");
    const blocks = read(BODY);
    const here = blocks[0].id;
    expect(body(moveLines(blocks, [here], idOf(blocks, "a"), true)!)).toBe(
      lines("top", OPEN, "a", NEXT, "b", END, HERE, "end"),
    );
    expect(body(moveLines(blocks, [here], idOf(blocks, "b"), false)!)).toBe(
      lines("top", HERE, OPEN, "a", NEXT, "b", END, "end"),
    );
  });
});

describe("the Markdown a page is shown and exported as", () => {
  it("is the body as it is, every mark in it", () => {
    const BODY = lines(
      OPEN,
      "> [!note] keys",
      NEXT,
      "b",
      END,
      HERE,
      "[a.pdf](node:f1)",
    );
    const blocks = read(BODY);
    expect(body(blocks)).toBe(BODY);
    expect(body(rereadMarkdown(BODY, blocks, () => "", "me"))).toBe(BODY);
  });
});

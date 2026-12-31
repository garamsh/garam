import { describe, expect, it } from "vitest";

import { fromMarkdown, rereadMarkdown, toMarkdown } from "../markdown";

const BODY = [
  "Prices:",
  "| Item   | Price |  Note |",
  "|:-------|------:|:-----:|",
  "| **A**  |  1,000|  a\\|b |",
  "| B | 2,000 |",
  "after",
].join("\n");

const none = () => "";
const table = () => fromMarkdown(BODY, "")[1];

describe("a table in the body", () => {
  it("is read as one line of rows and alignment", () => {
    const blocks = fromMarkdown(BODY, "");

    expect(blocks.map((b) => b.type)).toEqual(["p", "table", "p"]);
    expect(blocks[1].rows).toEqual([
      ["Item", "Price", "Note"],
      ["<b>A</b>", "1,000", "a|b"],
      ["B", "2,000", ""],
    ]);
    expect(blocks[1].align).toEqual([":--", "--:", ":-:"]);
  });

  it("is written as it was read where nothing changed", () => {
    expect(toMarkdown(fromMarkdown(BODY, ""), none)).toBe(BODY);
  });

  it("writes the changed row alone anew", () => {
    const blocks = fromMarkdown(BODY, "");
    const rows = table().rows!.map((r) => [...r]);
    rows[2][2] = "x|y<br>z";

    const written = toMarkdown(
      [blocks[0], { ...blocks[1], rows }, blocks[2]],
      none,
    );

    const lines = BODY.split("\n");
    lines[4] = "| B | 2,000 | x\\|y z |";
    expect(written).toBe(lines.join("\n"));
  });

  it("writes a row added to it, and one made here", () => {
    const b = table();
    const made = { ...b, source: undefined, rows: [["a"], ["b"]], align: [""] };

    expect(toMarkdown([made], none)).toBe("| a |\n| --- |\n| b |");
    const added = { ...b, rows: [...b.rows!, ["", "", ""]] };
    expect(toMarkdown([added], none).split("\n").at(-1)).toBe("|  |  |  |");
  });

  it.each([
    ["no row of dashes", "| a | b |\n| c | d |"],
    ["dashes for another count", "| a | b |\n| --- |"],
    ["no pipe before it", "a | b\n--- | ---"],
  ])("is left as words with %s", (_, markdown) => {
    const blocks = fromMarkdown(markdown, "");

    expect(blocks.map((b) => b.type)).not.toContain("table");
    expect(toMarkdown(blocks, none)).toBe(markdown);
  });

  it("ends before a row that holds more than its header", () => {
    const markdown = "| a |\n|---|\n| b | kept |";

    const blocks = fromMarkdown(markdown, "");

    expect(blocks.map((b) => b.type)).toEqual(["table", "p"]);
    expect(toMarkdown(blocks, none)).toBe(markdown);
  });

  it("is not taken into the line broken before it", () => {
    const blocks = fromMarkdown("line  \n| a |\n|---|", "");

    expect(blocks.map((b) => b.type)).toEqual(["p", "table"]);
  });

  it("keeps the lines around it when the body is read again", () => {
    const held = fromMarkdown(BODY, "");

    const again = rereadMarkdown(
      BODY.replace("2,000", "3,000"),
      held,
      none,
      "",
    );

    expect(again.map((b) => b.id).filter((_, i) => i !== 1)).toEqual([
      held[0].id,
      held[2].id,
    ]);
    expect(again[1].rows![2][1]).toBe("3,000");
  });
});

import { describe, expect, it } from "vitest";

import { changeBetween, changesBetween } from "./textSync";

describe("changeBetween", () => {
  it("finds the one span that changed", () => {
    expect(changeBetween("Ship it now.", "Ship it later.")).toEqual({
      start: 8,
      end: 11,
      inserted: "later",
    });
  });

  it("finds an insertion and a deletion", () => {
    expect(changeBetween("ab", "aXb")).toEqual({
      start: 1,
      end: 1,
      inserted: "X",
    });
    expect(changeBetween("aXb", "ab")).toEqual({
      start: 1,
      end: 2,
      inserted: "",
    });
  });

  it("finds nothing in equal texts", () => {
    expect(changeBetween("same", "same")).toEqual({
      start: 4,
      end: 4,
      inserted: "",
    });
  });

  it("does not overlap the ends it keeps", () => {
    expect(changeBetween("aaa", "aa")).toEqual({
      start: 2,
      end: 3,
      inserted: "",
    });
  });
});

describe("changesBetween", () => {
  it("keeps edits on distant lines apart", () => {
    const before = "one\ntwo\nthree\nfour\nfive\nsix\n";
    const after = "ONE\ntwo\nthree\nfour\nfive\nSIX\n";
    expect(changesBetween(before, after)).toEqual([
      { start: 0, end: 3, inserted: "ONE" },
      { start: 24, end: 27, inserted: "SIX" },
    ]);
  });

  it("finds an added last line that has no line break before it", () => {
    expect(changesBetween("x", "x\ny")).toEqual([
      { start: 1, end: 1, inserted: "\ny" },
    ]);
  });

  it("finds nothing between equal texts", () => {
    expect(changesBetween("a\nb", "a\nb")).toEqual([]);
  });

  it("applied in reverse order, the changes make the new text", () => {
    const before = "a\nb\nc\nd\ne\n";
    const after = "a\nB\nc\nd\nE\nf\n";
    let text = before;
    for (const c of changesBetween(before, after).reverse())
      text = text.slice(0, c.start) + c.inserted + text.slice(c.end);
    expect(text).toBe(after);
  });

  it("sets the unchanged ends aside and makes one change of a middle too long to compare", () => {
    const lines = (p: string) =>
      Array.from({ length: 600 }, (_, i) => `${p}${i}\n`).join("");
    const before = `top\n${lines("a")}bottom\n`;
    const after = `TOP\n${lines("b")}bottom\n`;
    const changes = changesBetween(before, after);
    expect(changes).toHaveLength(1);
    const [c] = changes;
    expect(before.slice(0, c.start) + c.inserted + before.slice(c.end)).toBe(
      after,
    );
  });
});

import { describe, expect, it } from "vitest";

import { makePage } from "../../../testing/cowork";
import type { Block } from "../../port/model";
import { rebase } from "../rebase";

const line = (id: string, text = id, over: Partial<Block> = {}): Block => ({
  id,
  type: "p",
  text,
  by: "me",
  ...over,
});
const lines = (ids: string) => [...ids].map((id) => line(id));
const page = (blocks: Block[]) => makePage("p", { blocks });

const merged = (base: string, mine: string, theirs: string) => {
  const r = rebase(
    page(lines(base)),
    { blocks: lines(mine) },
    page(lines(theirs)),
  );
  expect(r.conflict).toBeNull();
  const { blocks } = r.take("mine");
  return (blocks ?? lines(theirs)).map((b) => b.id).join("");
};

describe("the order of the lines after two writers", () => {
  it("keeps the person's order where only they moved a line", () => {
    expect(merged("abc", "cab", "abc")).toBe("cab");
    expect(merged("ab", "ba", "ab")).toBe("ba");
  });

  it("keeps the other's order where only they moved a line", () => {
    expect(merged("abc", "abc", "cab")).toBe("cab");
  });

  it("keeps the person's order beside a line the other added", () => {
    expect(merged("abc", "bca", "abxc")).toBe("bxca");
  });

  it("keeps both moves where each moved a line of their own", () => {
    // The person took d to the top, the other took a to the end.
    expect(merged("abcd", "dabc", "bcda")).toBe("dbca");
  });

  it("does not bring back a line the other took out", () => {
    expect(merged("abc", "cab", "ac")).toBe("ca");
  });
});

describe("the lines two writers changed", () => {
  it("keeps the other's new line where the person keeps their words of the line beside it", () => {
    const r = rebase(
      page([line("a", "one")]),
      { blocks: [line("a", "one, by me")] },
      page([line("x", "new"), line("a", "one, by them")]),
    );
    expect(r.conflict?.blocks.map((c) => c.id)).toEqual(["a"]);
    expect(r.take("mine").blocks?.map((b) => b.text)).toEqual([
      "new",
      "one, by me",
    ]);
  });

  it("meets no conflict where only who wrote the line or how it was read differs", () => {
    const r = rebase(
      page([line("a", "one"), line("b")]),
      { blocks: [line("a", "one, by me"), line("b")] },
      page([
        line("a", "one", {
          by: "minji",
          source: { markdown: "one", place: 0 },
        }),
        line("b", "b, by them", { by: "minji" }),
      ]),
    );
    expect(r.conflict).toBeNull();
    expect(r.take("mine").blocks?.map((b) => b.text)).toEqual([
      "one, by me",
      "b, by them",
    ]);
  });
});

import { describe, expect, it } from "vitest";

import { makePage } from "../../../testing/cowork";
import { fromMarkdown, toMarkdown } from "../../editor/markdown";
import { draftOf, putBack } from "../draft";

const titles = () => "Elsewhere";
const page = (body: string, version = 1, title = "T") =>
  makePage("p", { title, version, blocks: fromMarkdown(body, "me") });
const body = (...lines: string[]) => lines.join("\n");

// What the page `now` holds after the writing of `mine`, made over
// `read` while `out` was on its way, is put back onto it.
async function restored(
  read: string,
  mine: string,
  now: string,
  { out, version = 2 }: { out?: string; version?: number } = {},
) {
  const draft = await draftOf(
    page(read),
    page(mine),
    out === undefined ? null : { blocks: page(out).blocks },
    titles,
  );
  const fresh = page(now, version);
  const { change, left } = await putBack(draft!, 1, fresh, titles, "me");
  return {
    body: toMarkdown(change.blocks ?? fresh.blocks, titles),
    wrote: !!change.blocks,
    left: left?.lines,
    draft: draft!,
  };
}

describe("what a record of unsaved writing holds", () => {
  it("has the new lines and no unchanged line's text", async () => {
    const draft = await draftOf(
      page(body("alpha", "bravo", "charlie")),
      page(body("alpha", "delta", "charlie")),
      null,
      titles,
    );
    const held = JSON.stringify(draft);
    expect(held).toContain("delta");
    for (const saved of ["alpha", "bravo", "charlie", '"T"'])
      expect(held).not.toContain(saved);
  });

  it("is nothing where nothing is unsaved", async () => {
    const same = page(body("1. one", "[Old](node:abc)"));
    const renumbered = page(body("7. one", "[New](node:abc)"));
    expect(await draftOf(same, renumbered, null, titles)).toBeNull();
  });
});

describe("putting unsaved writing back", () => {
  it("puts it where it stood on the version it was made over", async () => {
    const got = await restored(
      body("a", "a", "a"),
      body("a", "b", "a"),
      body("a", "a", "a"),
      { version: 1 },
    );
    expect(got.body).toBe(body("a", "b", "a"));
  });

  it("puts it between its two lines on a later version", async () => {
    const got = await restored(
      body("a", "b", "c"),
      body("a", "B", "c"),
      body("new", "a", "b", "c"),
    );
    expect(got.body).toBe(body("new", "a", "B", "c"));
    expect(got.left).toBeUndefined();
  });

  it("stands a line once where the write was taken unanswered", async () => {
    const got = await restored(
      body("a", "z"),
      body("a", "Hello world", "z"),
      body("a", "Hel", "z"),
      { out: body("a", "Hel", "z") },
    );
    expect(got.body).toBe(body("a", "Hello world", "z"));
  });

  it("writes back words taken back while the others were out", async () => {
    const got = await restored(
      body("a", "b", "c"),
      body("a", "b", "c"),
      body("a", "B", "c"),
      { out: body("a", "B", "c") },
    );
    expect(got.body).toBe(body("a", "b", "c"));
  });

  it("sends nothing the page already holds", async () => {
    const got = await restored(
      body("a", "z"),
      body("a", "new", "z"),
      body("a", "new", "z"),
    );
    expect(got.wrote).toBe(false);
    expect(got.left).toBeUndefined();
  });

  it("writes over no line where one of two alike is gone", async () => {
    const got = await restored(
      body("x", "x", "end"),
      body("y", "x", "end"),
      body("x", "end"),
    );
    expect(got.body).toBe(body("x", "end"));
    expect(got.left).toEqual(["y"]);
  });

  it("places nothing where its two lines stand twice", async () => {
    const got = await restored(
      body("a", "b"),
      body("a", "new", "b"),
      body("a", "b", "a", "b"),
    );
    expect(got.wrote).toBe(false);
    expect(got.left).toEqual(["new"]);
  });

  it("moves nothing where the moved line has no place", async () => {
    const got = await restored(
      body("m", "a", "b", "c"),
      body("a", "b", "m", "c"),
      body("m", "a", "b", "other", "c"),
    );
    expect(got.body).toBe(body("m", "a", "b", "other", "c"));
    expect(got.left).toEqual(["m"]);
  });

  it("brings back a list's, a file's and a hidden line", async () => {
    const kept = ["1. one", "2. two", "[a.txt](file:pc:abc)", "<!-- bot x -->"];
    const got = await restored(
      body("top", "end"),
      body("top", ...kept, "end"),
      body("9. first", "top", "end"),
    );
    expect(got.body).toBe(body("9. first", "top", ...kept, "end"));
  });

  it.each([
    ["the title read", "Old", "New"],
    ["the title sent", "Sent", "New"],
    ["another title", "Theirs", undefined],
  ])("over %s", async (_, now, written) => {
    const draft = await draftOf(
      page("", 1, "Old"),
      page("", 1, "New"),
      { title: "Sent" },
      titles,
    );
    const got = await putBack(draft!, 1, page("", 2, now), titles, "me");
    expect(got.change.title).toBe(written);
    expect(got.left?.title).toBe(written ? undefined : "New");
  });
});

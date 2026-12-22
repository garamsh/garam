import { describe, expect, it } from "vitest";

import { block } from "../blocks";
import { fromMarkdown, toMarkdown } from "../markdown";
import type { Page, Pages } from "../../port/model";
import { applyStep, changedPages, pageBack } from "../undo";

const page = (id: string, over: Partial<Page> = {}): Page => ({
  id,
  version: 1,
  parent: null,
  title: id,
  blocks: [],
  values: {},
  valueBy: {},
  sheet: [],
  view: "list",
  collection: false,
  order: 0,
  by: "me",
  at: 0,
  ...over,
});

const state = (...pages: Page[]): Pages => ({
  pages: Object.fromEntries(pages.map((p) => [p.id, p])),
});

const a = block("p", "me", "one");
const b = block("p", "me", "two");

describe("undo", () => {
  it("lists the pages a change altered, and only those", () => {
    const before = state(page("x", { blocks: [a] }), page("y"));
    const after = state(page("x", { blocks: [a, b] }), page("y"));
    const changed = changedPages(before, after);
    expect(Object.keys(changed)).toEqual(["x"]);
    expect(changed.x.before?.blocks).toHaveLength(1);
    expect(changed.x.after?.blocks).toHaveLength(2);
  });

  it("takes a person's change back and brings it forward again", () => {
    const before = state(page("x", { blocks: [a] }));
    const after = state(page("x", { blocks: [{ ...a, text: "one!" }] }));
    const step = { by: "me", at: 1, pages: changedPages(before, after) };
    const undone = applyStep(after, step, true);
    expect(undone.pages.x.blocks[0].text).toBe("one");
    const redone = applyStep(undone, step, false);
    expect(redone.pages.x.blocks[0].text).toBe("one!");
  });

  it("removes a line the change added and restores one it removed", () => {
    const added = pageBack(
      page("x", { blocks: [a, b] }),
      page("x", { blocks: [a] }),
      page("x", { blocks: [a, b] }),
    );
    expect(added.blocks.map((l) => l.id)).toEqual([a.id]);

    const removed = pageBack(
      page("x", { blocks: [a] }),
      page("x", { blocks: [a, b] }),
      page("x", { blocks: [a] }),
    );
    expect(removed.blocks.map((l) => l.id)).toEqual([a.id, b.id]);
  });

  it("leaves a line someone else changed since as they left it", () => {
    const mine = { ...a, text: "mine" };
    const bots = { ...a, text: "a bot rewrote it", by: "loa" };
    const out = pageBack(
      page("x", { blocks: [bots] }),
      page("x", { blocks: [a] }),
      page("x", { blocks: [mine] }),
    );
    expect(out.blocks[0].text).toBe("a bot rewrote it");
  });

  it("keeps what others added elsewhere on the page", () => {
    const theirs = block("p", "minji", "theirs");
    const out = pageBack(
      page("x", { title: "mine", blocks: [a, theirs] }),
      page("x", { title: "was", blocks: [a] }),
      page("x", { title: "mine", blocks: [a] }),
    );
    expect(out.title).toBe("was");
    expect(out.blocks.map((l) => l.id)).toEqual([a.id, theirs.id]);
  });

  it("brings back no title of a task, only its link", () => {
    const titled = { ...block("page", "me", "", { ref: "t1" }), id: "l" };
    const known = { ...titled, task: true as const };
    const out = pageBack(
      page("x", { blocks: [known] }),
      page("x", { blocks: [titled, a] }),
      page("x", { blocks: [known] }),
    );
    expect(toMarkdown(out.blocks, () => "A secret")).toBe(
      `[](node:t1)\n${a.text}`,
    );
  });

  it("brings back no title that was read of a page nobody asked about", () => {
    const [titled] = fromMarkdown("[A secret](node:t1)", "me");
    const out = pageBack(
      page("x", { blocks: [a] }),
      page("x", { blocks: [titled, a] }),
      page("x", { blocks: [a] }),
    );
    // The app's tree holds no task.
    expect(toMarkdown(out.blocks, () => "")).toBe(`[](node:t1)\n${a.text}`);
    expect(toMarkdown(out.blocks, () => "A page")).toBe(
      `[A page](node:t1)\n${a.text}`,
    );
  });

  it("sets values back one by one", () => {
    const out = pageBack(
      page("x", { values: { s: "doing", n: 2 }, valueBy: { s: "me" } }),
      page("x", { values: { n: 2 } }),
      page("x", { values: { s: "doing", n: 2 } }),
    );
    expect(out.values).toEqual({ n: 2 });
  });

  it("removes a page the change made, and makes one it removed", () => {
    const before = state(page("x"));
    const after = state(page("x"), page("y"));
    const made = { by: "me", at: 1, pages: changedPages(before, after) };
    expect(Object.keys(applyStep(after, made, true).pages)).toEqual(["x"]);
    expect(Object.keys(applyStep(before, made, false).pages)).toEqual([
      "x",
      "y",
    ]);
  });

  it("returns an order the change altered", () => {
    const c = block("p", "me", "three");
    const out = pageBack(
      page("x", { blocks: [c, b, a] }),
      page("x", { blocks: [a, b, c] }),
      page("x", { blocks: [c, b, a] }),
    );
    expect(out.blocks.map((l) => l.id)).toEqual([a.id, b.id, c.id]);
  });
});

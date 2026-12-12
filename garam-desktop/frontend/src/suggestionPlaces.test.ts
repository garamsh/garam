import { describe, expect, it } from "vitest";
import * as Y from "yjs";

import type { Suggestion } from "./hub";
import { placedThrough } from "./suggestionPlaces";

const suggestion = (
  start: number,
  end: number,
  over: Partial<Suggestion> = {},
): Suggestion =>
  ({
    id: "s",
    old: "",
    new: "x",
    place: { start, end },
    ...over,
  }) as Suggestion;

// A document of text, and its state vector as the hub would answer it.
function checkpointed(text: string) {
  const doc = new Y.Doc();
  const t = doc.getText("content");
  t.insert(0, text);
  return { doc, t, vector: Y.encodeSnapshot(Y.snapshot(doc)) };
}

const place = (t: Y.Text, vector: Uint8Array | undefined, s: Suggestion) =>
  placedThrough(t, vector, [s])[0].place;

describe("placedThrough", () => {
  it("leaves a place as it is where the text holds nothing the checkpoint did not", () => {
    const { t, vector } = checkpointed("Ship it now.");
    expect(place(t, vector, suggestion(8, 11))).toEqual({ start: 8, end: 11 });
    expect(place(t, vector, suggestion(7, 7))).toEqual({ start: 7, end: 7 });
  });

  it("leaves suggestions whole where there is no vector", () => {
    const { t } = checkpointed("Ship it now.");
    const all = [suggestion(1, 2)];
    expect(placedThrough(t, undefined, all)).toBe(all);
  });

  it("moves a place past text typed before it since the checkpoint", () => {
    const { t, vector } = checkpointed("Ship it now.");
    t.insert(0, "# ");
    expect(place(t, vector, suggestion(8, 11))).toEqual({ start: 10, end: 13 });
    expect(place(t, vector, suggestion(7, 7))).toEqual({ start: 9, end: 9 });
  });

  it("does not move a place for text typed after it", () => {
    const { t, vector } = checkpointed("Ship it now.");
    t.insert(12, " Soon.");
    expect(place(t, vector, suggestion(8, 11))).toEqual({ start: 8, end: 11 });
  });

  it("stretches a span over text typed inside it, and puts an insertion before text typed at its place", () => {
    const { t, vector } = checkpointed("Ship it now.");
    t.insert(9, "XX");
    expect(place(t, vector, suggestion(8, 11))).toEqual({ start: 8, end: 13 });
    expect(place(t, vector, suggestion(7, 7))).toEqual({ start: 7, end: 7 });
    t.insert(7, "YY");
    expect(place(t, vector, suggestion(7, 7))).toEqual({ start: 7, end: 7 });
  });

  it("counts an edit of another client the checkpoint held, and one it did not", () => {
    const { doc, t } = checkpointed("Ship it now.");
    const other = new Y.Doc();
    Y.applyUpdate(other, Y.encodeStateAsUpdate(doc));
    other.getText("content").insert(4, "!");
    Y.applyUpdate(doc, Y.encodeStateAsUpdate(other, Y.encodeStateVector(doc)));
    const held = Y.encodeSnapshot(Y.snapshot(doc));
    expect(place(t, held, suggestion(9, 12))).toEqual({ start: 9, end: 12 });

    other.getText("content").insert(0, "> ");
    Y.applyUpdate(doc, Y.encodeStateAsUpdate(other, Y.encodeStateVector(doc)));
    expect(t.toString()).toBe("> Ship! it now.");
    expect(place(t, held, suggestion(9, 12))).toEqual({ start: 11, end: 14 });
  });

  it("keeps places aligned after text deleted since the checkpoint", () => {
    const { t, vector } = checkpointed("Ship it now.");
    t.delete(0, 1);
    // Before the deleted unit, after it, and across none of it.
    expect(place(t, vector, suggestion(8, 11))).toEqual({ start: 7, end: 10 });
    expect(place(t, vector, suggestion(7, 7))).toEqual({ start: 6, end: 6 });
    expect(place(t, vector, suggestion(1, 4))).toEqual({ start: 0, end: 3 });
    expect(place(t, vector, suggestion(12, 12))).toEqual({
      start: 11,
      end: 11,
    });
  });

  it("maps a span that holds text deleted inside it, and one that ends at it", () => {
    const { t, vector } = checkpointed("Ship it now.");
    t.delete(5, 3);
    expect(t.toString()).toBe("Ship now.");
    const inside = place(t, vector, suggestion(3, 11));
    expect(inside).toEqual({ start: 3, end: 8 });
    const wholly = place(t, vector, suggestion(5, 8));
    expect(wholly).toEqual({ start: 5, end: 5 });
    // An insertion beside the deleted text stands where it was.
    expect(place(t, vector, suggestion(5, 5))).toEqual({ start: 5, end: 5 });
    expect(place(t, vector, suggestion(8, 8))).toEqual({ start: 5, end: 5 });
  });

  it("leaves text deleted after a place where it is", () => {
    const { t, vector } = checkpointed("Ship it now.");
    t.delete(9, 3);
    expect(place(t, vector, suggestion(0, 4))).toEqual({ start: 0, end: 4 });
    expect(place(t, vector, suggestion(7, 7))).toEqual({ start: 7, end: 7 });
  });

  it("counts text that reached the page already deleted by another client", () => {
    const { doc } = checkpointed("Ship it now.");
    const other = new Y.Doc();
    Y.applyUpdate(other, Y.encodeStateAsUpdate(doc));
    other.getText("content").insert(5, "XX");
    // The hub held the other client's text, which it then deleted.
    const hubDoc = new Y.Doc();
    Y.applyUpdate(hubDoc, Y.encodeStateAsUpdate(other));
    const vector = Y.encodeSnapshot(Y.snapshot(hubDoc));
    other.getText("content").delete(5, 2);
    // The page receives the text and its deletion together.
    const page = new Y.Doc();
    Y.applyUpdate(page, Y.encodeStateAsUpdate(other));
    const t = page.getText("content");
    expect(t.toString()).toBe("Ship it now.");
    expect(place(t, vector, suggestion(7, 9))).toEqual({ start: 5, end: 7 });
    expect(place(t, vector, suggestion(7, 7))).toEqual({ start: 5, end: 5 });
  });

  it("does not count text the checkpoint had already deleted", () => {
    const { t } = checkpointed("Ship it now.");
    t.delete(0, 5);
    const vector = Y.encodeSnapshot(Y.snapshot(t.doc as Y.Doc));
    t.insert(0, "# ");
    expect(t.toString()).toBe("# it now.");
    expect(place(t, vector, suggestion(0, 2))).toEqual({ start: 2, end: 4 });
    expect(place(t, vector, suggestion(3, 3))).toEqual({ start: 5, end: 5 });
  });

  it("drops every place where the page lacks an edit the checkpoint held", () => {
    const { doc } = checkpointed("Ship it now.");
    const behind = new Y.Doc();
    Y.applyUpdate(behind, Y.encodeStateAsUpdate(doc));
    const hub = new Y.Doc();
    Y.applyUpdate(hub, Y.encodeStateAsUpdate(doc));
    hub.getText("content").insert(0, "# ");
    const vector = Y.encodeSnapshot(Y.snapshot(hub));
    expect(
      place(behind.getText("content"), vector, suggestion(8, 11)),
    ).toBeNull();
  });

  it("counts a unit as UTF-16 does", () => {
    const { t, vector } = checkpointed("a🌱 now");
    t.insert(0, "# ");
    expect(place(t, vector, suggestion(4, 7))).toEqual({ start: 6, end: 9 });
  });

  it("drops a place the checkpoint's text does not reach", () => {
    const { t, vector } = checkpointed("Ship");
    expect(place(t, vector, suggestion(2, 9))).toBeNull();
    expect(place(t, vector, suggestion(0, 0, { place: null }))).toBeNull();
  });
});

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
  return { doc, t, vector: Y.encodeStateVector(doc) };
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
    const held = Y.encodeStateVector(doc);
    expect(place(t, held, suggestion(9, 12))).toEqual({ start: 9, end: 12 });

    other.getText("content").insert(0, "> ");
    Y.applyUpdate(doc, Y.encodeStateAsUpdate(other, Y.encodeStateVector(doc)));
    expect(t.toString()).toBe("> Ship! it now.");
    expect(place(t, held, suggestion(9, 12))).toEqual({ start: 11, end: 14 });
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

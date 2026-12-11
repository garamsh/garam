import { describe, expect, it } from "vitest";
import * as Y from "yjs";

import { changeBetween, holdSelection, writeText } from "./textSync";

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

describe("writeText", () => {
  it("changes only the span that differs, so another editor's change stays", () => {
    const doc = new Y.Doc();
    const text = doc.getText("content");
    text.insert(0, "Plan: ship it.");
    const other = new Y.Doc();
    Y.applyUpdate(other, Y.encodeStateAsUpdate(doc));
    other.getText("content").insert(0, "# ");

    writeText(text, "Plan: ship it today.");
    Y.applyUpdate(other, Y.encodeStateAsUpdate(doc));
    Y.applyUpdate(doc, Y.encodeStateAsUpdate(other));

    expect(doc.getText("content").toString()).toBe("# Plan: ship it today.");
    expect(other.getText("content").toString()).toBe("# Plan: ship it today.");
  });

  it("sends nothing for the same text", () => {
    const doc = new Y.Doc();
    const text = doc.getText("content");
    text.insert(0, "x");
    let updates = 0;
    doc.on("update", () => updates++);
    writeText(text, "x");
    expect(updates).toBe(0);
  });
});

describe("holdSelection", () => {
  it("moves a selection with what is typed before it", () => {
    const doc = new Y.Doc();
    const text = doc.getText("content");
    text.insert(0, "hello world");
    const held = holdSelection(text, 6, 11);
    text.insert(0, ">> ");
    expect(held()).toEqual({ start: 9, end: 14 });
  });
});

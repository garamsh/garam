import type { ExcalidrawElement } from "@excalidraw/excalidraw/element/types";
import { expect, test } from "vitest";

import {
  canvasOf,
  decodeCanvas,
  encodeCanvas,
  canvasProblem,
  newPage,
} from "./canvasDocument";

const element = (id: string, over: object = {}) =>
  ({
    id,
    type: "rectangle",
    x: 1,
    y: 2,
    isDeleted: false,
    ...over,
  }) as ExcalidrawElement;

test("pages and their elements come back as they were written", () => {
  const canvas = [
    { id: "a", name: "Cover — 표지", elements: [element("1"), element("2")] },
    { id: "b", name: "Empty", elements: [] },
  ];
  expect(decodeCanvas(encodeCanvas(canvas))).toEqual(canvas);
});

test("each element is a line of its own, so a change to one is one line", () => {
  const lines = encodeCanvas([
    {
      id: "a",
      name: "P",
      elements: [element("1", { text: "two\nlines" }), element("2")],
    },
  ]).split("\n");
  expect(lines).toHaveLength(4);
  expect(lines[0]).toBe("garam-canvas 1");
});

test("an element deleted on the board is not kept", () => {
  const kept = decodeCanvas(
    encodeCanvas([
      {
        id: "a",
        name: "P",
        elements: [element("1", { isDeleted: true }), element("2")],
      },
    ]),
  );
  expect(kept[0].elements.map((e) => e.id)).toEqual(["2"]);
});

test("text that is not what a canvas is written as is not read as one", () => {
  expect(canvasOf("just text")).toBeUndefined();
  expect(canvasOf("garam-canvas 1\n{}")).toBeUndefined();
  expect(canvasOf("garam-canvas 1\n# not json")).toBeUndefined();
  expect(canvasOf("garam-canvas 1")).toBeUndefined();
});

test("pages made one after another have ids of their own", () => {
  expect(newPage("a").id).not.toBe(newPage("a").id);
});

test("what the hub would refuse is told in a line, and what it keeps is not", () => {
  const page = (elements: ExcalidrawElement[]) => ({
    id: "a",
    name: "P",
    elements,
  });
  expect(canvasProblem([page([element("1")])])).toBeUndefined();
  expect(
    canvasProblem(
      Array.from({ length: 33 }, (_, i) => ({ ...page([]), id: `${i}` })),
    ),
  ).toBe("A canvas has at most 32 pages.");
  expect(
    canvasProblem([
      page(Array.from({ length: 1001 }, (_, i) => element(`${i}`))),
    ]),
  ).toBe("A page has at most 1000 elements.");
  expect(
    canvasProblem([page([element("1", { points: "x".repeat(17 << 10) })])]),
  ).toBe("One drawing is over 16 KiB: draw it in smaller strokes.");
  expect(
    canvasProblem(
      Array.from({ length: 12 }, (_, i) => ({
        id: `${i}`,
        name: "P",
        elements: Array.from({ length: 4 }, (_, j) =>
          element(`${j}`, { text: "x".repeat(3 << 10) }),
        ),
      })),
    ),
  ).toBe("The canvas is over 128 KiB. Remove something to draw more.");
});

test("an element deleted on the board is not counted against the limits", () => {
  const deleted = element("1", {
    isDeleted: true,
    points: "x".repeat(17 << 10),
  });
  expect(
    canvasProblem([{ id: "a", name: "P", elements: [deleted] }]),
  ).toBeUndefined();
});

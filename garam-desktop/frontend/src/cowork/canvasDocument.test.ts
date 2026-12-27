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
import { translate } from "../i18n";

// What canvasProblem says, in English or Korean.
const told = (canvas: Parameters<typeof canvasProblem>[0], language = "en") => {
  const refused = canvasProblem(canvas);
  return (
    refused && translate(language as "en" | "ko", refused.word, refused.values)
  );
};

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
  expect(told([page([element("1")])])).toBeUndefined();
  expect(
    told(Array.from({ length: 33 }, (_, i) => ({ ...page([]), id: `${i}` }))),
  ).toBe("A canvas has at most 32 pages.");
  expect(
    told([page(Array.from({ length: 1001 }, (_, i) => element(`${i}`)))]),
  ).toBe("A page has at most 1000 elements.");
  expect(told([page([element("1", { points: "x".repeat(17 << 10) })])])).toBe(
    "One drawing is over 16 KiB: draw it in smaller strokes.",
  );
  expect(
    told(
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
  expect(told([{ id: "a", name: "P", elements: [deleted] }])).toBeUndefined();
});

test("what the hub would refuse in an element is told before it is sent", () => {
  const page = (e: object) => [
    { id: "a", name: "A", elements: [element("1", e)] },
  ];
  const problem = (e: object) => told(page(e));
  expect(problem({})).toBeUndefined();
  expect(problem({ text: "x".repeat(9 << 10) })).toMatch(/text is at most 8/);
  expect(
    problem({ points: Array.from({ length: 5001 }, () => [0, 0]) }),
  ).toMatch(/at most 5000 points/);
  expect(problem({ points: [[0, 2e7]] })).toMatch(/point/);
  expect(problem({ x: 2e7 })).toMatch(/position/);
  expect(problem({ strokeColor: "url(#x)" })).toMatch(/not a colour/);
  expect(
    problem({ strokeColor: "#ff0000", backgroundColor: "transparent" }),
  ).toBeUndefined();
  expect(problem({ strokeWidth: 101 })).toMatch(/stroke/);
  expect(problem({ opacity: 101 })).toMatch(/Opacity/);
  expect(problem({ fontSize: 1001 })).toMatch(/font size/);
  expect(told([{ id: "a", name: "x".repeat(201), elements: [] }])).toMatch(
    /page name/,
  );
});

test("content that is not lines of pages and elements does not read as a canvas", () => {
  expect(canvasOf("hello")).toBeUndefined();
  expect(
    canvasOf('garam-canvas 1\n# {"id":"a","name":"A"}\n5'),
  ).toBeUndefined();
  expect(
    canvasOf('garam-canvas 1\n# {"id":"a","name":"A"}\nnull'),
  ).toBeUndefined();
  expect(canvasOf('garam-canvas 1\n# {"id":1,"name":"A"}')).toBeUndefined();
});

test("what the hub refuses does not read as a canvas, rule by rule", () => {
  const page = (id: string) => `# {"id":"${id}","name":"A"}`;
  const el = (id: string, type = "rectangle") =>
    JSON.stringify({ id, type, x: 0, y: 0 });
  const canvas = (...lines: string[]) =>
    ["garam-canvas 1", ...lines].join("\n");
  expect(canvasOf(canvas(page("a"), el("1")))).toBeDefined();
  expect(canvasOf(canvas(page("a"), el("1")) + "\n")).toBeDefined();
  expect(canvasOf(canvas(page(""), el("1")))).toBeUndefined();
  expect(canvasOf(canvas(page("a"), page("a")))).toBeUndefined();
  expect(canvasOf(canvas(page("a"), el("1"), el("1")))).toBeUndefined();
  expect(canvasOf(canvas(page("a"), el("1", "star")))).toBeUndefined();
  expect(canvasOf(canvas(page("a"), "", el("1")))).toBeUndefined();
  expect(canvasOf(canvas(el("1"), page("a")))).toBeUndefined();
  expect(canvasOf(canvas(page("a"), el("")))).toBeUndefined();
  expect(
    canvasOf(
      canvas(
        page("a"),
        JSON.stringify({
          id: "1",
          type: "text",
          text: "x".repeat(9000),
          x: 0,
          y: 0,
        }),
      ),
    ),
  ).toBeUndefined();
  // The same id on two pages is fine.
  expect(
    canvasOf(canvas(page("a"), el("1"), page("b"), el("1"))),
  ).toBeDefined();
});

test("the hub's size limits are measured on the text it is given, not on what is written back", () => {
  const page = '# {"id":"a","name":"A"}';
  const el = (id: string, pad = 0) =>
    JSON.stringify({ id, type: "rectangle", x: 0, y: 0 }) + " ".repeat(pad);
  const canvas = (...lines: string[]) =>
    ["garam-canvas 1", page, ...lines].join("\n");
  // Spaces after an element are text the hub counts and encodeCanvas
  // does not write back.
  const padded = Array.from({ length: 130 }, (_, i) => el(`e${i}`, 1000));
  expect(encodeCanvas(decodeCanvas(canvas(...padded.slice(0, 100))))).not.toBe(
    canvas(...padded.slice(0, 100)),
  );
  expect(canvasOf(canvas(...padded.slice(0, 100)))).toBeDefined();
  expect(canvasOf(canvas(...padded))).toBeUndefined();
  // One line over what an element may be, by its spaces alone.
  expect(canvasOf(canvas(el("a", 16 << 10)))).toBeUndefined();
  expect(canvasOf(canvas(el("a", 1000)))).toBeDefined();
});

test("what the hub would refuse is told in Korean too", () => {
  const page = (e: object) => [
    { id: "a", name: "A", elements: [element("1", e)] },
  ];
  expect(told(page({ opacity: 101 }), "ko")).toBe(
    "불투명도는 0에서 100 사이입니다.",
  );
  expect(told(page({ strokeColor: "url(#x)" }), "ko")).toBe(
    "“url(#x)”은(는) 색이 아닙니다.",
  );
  expect(
    told(
      Array.from({ length: 33 }, (_, i) => ({
        id: `${i}`,
        name: "P",
        elements: [],
      })),
      "ko",
    ),
  ).toBe("캔버스에는 페이지가 최대 32개까지 있을 수 있습니다.");
});

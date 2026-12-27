import type { ExcalidrawElement } from "@excalidraw/excalidraw/element/types";

import type { Word } from "../messages.en";

// A canvas is kept as a document's text, so the hub stores, versions and
// merges it like any other. The first line says it is one; a page is a
// "# " line holding its id and name as JSON, and the lines under it are
// its elements, one JSON object each in drawing order. A change to one
// element is a change to one line, which the hub's line merge keeps
// apart from a change to another.
const SIGNATURE = "garam-canvas 1";
const PAGE = "# ";
const ELEMENT_TYPES: readonly string[] = [
  "rectangle",
  "diamond",
  "ellipse",
  "arrow",
  "line",
  "freedraw",
  "text",
  "frame",
  "image",
];

export interface CanvasPage {
  id: string;
  name: string;
  elements: readonly ExcalidrawElement[];
}

let pages = 0;

// A page with an id no other of the canvas has, which another editor
// adding a page at the same time does not repeat.
export const newPage = (name: string): CanvasPage => ({
  id: `${Date.now().toString(36)}${(pages++).toString(36)}${Math.random().toString(36).slice(2, 6)}`,
  name,
  elements: [],
});

export const emptyCanvas = (): CanvasPage[] => [newPage("Page 1")];

export function encodeCanvas(canvas: readonly CanvasPage[]): string {
  const lines = [SIGNATURE];
  for (const page of canvas) {
    lines.push(PAGE + JSON.stringify({ id: page.id, name: page.name }));
    for (const element of page.elements) {
      if (!element.isDeleted) lines.push(JSON.stringify(element));
    }
  }
  return lines.join("\n");
}

// decodeCanvas reads the pages of a canvas's content. It throws for a
// line that is not what encodeCanvas writes. Its only caller, canvasOf,
// swallows what it throws and shows the text as it is, so no person reads
// these messages and they are not worded.
export function decodeCanvas(content: string): CanvasPage[] {
  // The hub measures the text it is given, not what encodeCanvas would
  // write of it.
  if (bytes(content) > MAX_CANVAS_BYTES)
    throw new Error(`The canvas is over ${MAX_CANVAS_BYTES >> 10} KiB.`);
  const lines = content.split("\n");
  if (lines[0] !== SIGNATURE) throw new Error("this is not a canvas");
  const canvas: CanvasPage[] = [];
  const pageIds = new Set<string>();
  let elementIds = new Set<string>();
  lines.slice(1).forEach((line, i, rest) => {
    if (line.startsWith(PAGE)) {
      const { id, name } = JSON.parse(line.slice(PAGE.length)) as {
        id: unknown;
        name: unknown;
      };
      if (typeof id !== "string" || typeof name !== "string")
        throw new Error("a page has an id and a name");
      if (id === "" || pageIds.has(id))
        throw new Error("a page needs an id no other has");
      pageIds.add(id);
      elementIds = new Set();
      canvas.push({ id, name, elements: [] });
    } else if (line === "") {
      // Only the end of the text may be a line break.
      if (i !== rest.length - 1) throw new Error("a line is empty");
    } else {
      const page = canvas[canvas.length - 1];
      if (!page) throw new Error("an element comes before any page");
      if (bytes(line) > MAX_ELEMENT_BYTES)
        throw new Error(`An element is at most ${MAX_ELEMENT_BYTES} bytes.`);
      const element = JSON.parse(line) as ExcalidrawElement | null;
      if (
        typeof element !== "object" ||
        element === null ||
        Array.isArray(element) ||
        typeof element.id !== "string" ||
        element.id === ""
      )
        throw new Error("an element is an object with an id");
      if (!ELEMENT_TYPES.includes(element.type))
        throw new Error("an element has a type the hub keeps");
      if (elementIds.has(element.id))
        throw new Error("an element id stands twice on a page");
      elementIds.add(element.id);
      (page.elements as ExcalidrawElement[]).push(element);
    }
  });
  if (canvas.length === 0) throw new Error("a canvas has a page");
  // The hub counts every line, a deleted element too.
  const refused = canvasProblem(
    canvas.map((p) => ({
      ...p,
      elements: p.elements.map((e) => ({ ...e, isDeleted: false })),
    })),
  );
  if (refused) throw new Error("the canvas is over a limit the hub keeps");
  return canvas;
}

// canvasOf reads content as a canvas, or answers nothing where it does
// not read as one, so it is shown as the text it is.
export function canvasOf(content: string): CanvasPage[] | undefined {
  try {
    return decodeCanvas(content);
  } catch {
    return undefined;
  }
}

// What the hub keeps a canvas within (ADR-0229): the document's bytes
// beside pages, elements and the line of one element.
export const MAX_CANVAS_BYTES = 128 << 10;
export const MAX_CANVAS_PAGES = 32;
export const MAX_PAGE_ELEMENTS = 1000;
export const MAX_ELEMENT_BYTES = 16 << 10;
export const MAX_PAGE_NAME_CHARS = 200;
const MAX_TEXT_BYTES = 8 << 10;
const MAX_POINTS = 5000;
const MAX_COORDINATE = 1e7;
const MAX_STROKE_WIDTH = 100;
const MAX_FONT_SIZE = 1000;
// The colours the hub keeps: a hex colour, a function colour of numbers
// or a plain name.
const COLOR =
  /^(?:#[0-9a-fA-F]{3,8}|[a-zA-Z]{1,30}|(?:rgb|hsl)a?\([0-9 ,.%/]{1,60}\))$/;

const bytes = (s: string) => new TextEncoder().encode(s).length;

// Why the hub would refuse a canvas: the word that says it, which the
// caller words in the person's language with t, and what fills it.
export interface CanvasProblem {
  word: Word;
  values?: Record<string, string>;
}

const problem = (word: Word, values?: Record<string, string>) => ({
  word,
  values,
});

// elementProblem says why the hub would refuse one element, or answers
// nothing where it keeps it.
function elementProblem(e: ExcalidrawElement): CanvasProblem | undefined {
  const f = e as unknown as Record<string, unknown>;
  const far = (v: unknown) =>
    typeof v === "number" && (Number.isNaN(v) || Math.abs(v) > MAX_COORDINATE);
  if ([f.x, f.y, f.width, f.height].some(far))
    return problem("canvas.problem.position");
  const range = (v: unknown, max: number) =>
    typeof v === "number" && (v < 0 || v > max);
  if (range(f.strokeWidth, MAX_STROKE_WIDTH))
    return problem("canvas.problem.stroke", {
      max: `${MAX_STROKE_WIDTH}`,
    });
  if (range(f.opacity, 100)) return problem("canvas.problem.opacity");
  if (range(f.fontSize, MAX_FONT_SIZE))
    return problem("canvas.problem.fontSize", { max: `${MAX_FONT_SIZE}` });
  if (Array.isArray(f.points)) {
    if (f.points.length > MAX_POINTS)
      return problem("canvas.problem.points", { max: `${MAX_POINTS}` });
    if (f.points.some((p) => Array.isArray(p) && (far(p[0]) || far(p[1]))))
      return problem("canvas.problem.point");
  }
  if (typeof f.text === "string" && bytes(f.text) > MAX_TEXT_BYTES)
    return problem("canvas.problem.text", { kib: `${MAX_TEXT_BYTES >> 10}` });
  for (const c of [f.strokeColor, f.backgroundColor])
    if (typeof c === "string" && c !== "" && !COLOR.test(c))
      return problem("canvas.problem.color", { color: c });
  return undefined;
}

// canvasProblem says, in a line for the person drawing, why the hub
// would refuse the canvas, or answers nothing where it keeps it.
export function canvasProblem(
  canvas: readonly CanvasPage[],
): CanvasProblem | undefined {
  if (canvas.length > MAX_CANVAS_PAGES)
    return problem("canvas.problem.pages", { max: `${MAX_CANVAS_PAGES}` });
  for (const page of canvas) {
    if ([...page.name].length > MAX_PAGE_NAME_CHARS)
      return problem("canvas.problem.pageName", {
        max: `${MAX_PAGE_NAME_CHARS}`,
      });
    const kept = page.elements.filter((e) => !e.isDeleted);
    if (kept.length > MAX_PAGE_ELEMENTS)
      return problem("canvas.problem.elements", {
        max: `${MAX_PAGE_ELEMENTS}`,
      });
    for (const e of kept) {
      const refused = elementProblem(e);
      if (refused) return refused;
    }
    if (kept.some((e) => bytes(JSON.stringify(e)) > MAX_ELEMENT_BYTES))
      return problem("canvas.problem.drawing", {
        kib: `${MAX_ELEMENT_BYTES >> 10}`,
      });
  }
  if (bytes(encodeCanvas(canvas)) > MAX_CANVAS_BYTES)
    return problem("canvas.problem.size", { kib: `${MAX_CANVAS_BYTES >> 10}` });
  return undefined;
}

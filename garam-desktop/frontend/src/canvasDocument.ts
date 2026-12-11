import type { ExcalidrawElement } from "@excalidraw/excalidraw/element/types";

// A canvas is kept as a document's text, so the hub stores, versions and
// merges it like any other. The first line says it is one; a page is a
// "# " line holding its id and name as JSON, and the lines under it are
// its elements, one JSON object each in drawing order. A change to one
// element is a change to one line, which the hub's line merge keeps
// apart from a change to another.
const SIGNATURE = "garam-canvas 1";
const PAGE = "# ";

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
// line that is not what encodeCanvas writes.
export function decodeCanvas(content: string): CanvasPage[] {
  const [signature, ...lines] = content.split("\n");
  if (signature !== SIGNATURE) throw new Error("this is not a canvas");
  const canvas: (Omit<CanvasPage, "elements"> & {
    elements: ExcalidrawElement[];
  })[] = [];
  for (const line of lines) {
    if (line.startsWith(PAGE)) {
      const { id, name } = JSON.parse(line.slice(PAGE.length)) as {
        id: string;
        name: string;
      };
      canvas.push({ id, name, elements: [] });
    } else if (line) {
      const page = canvas[canvas.length - 1];
      if (!page) throw new Error("an element comes before any page");
      page.elements.push(JSON.parse(line) as ExcalidrawElement);
    }
  }
  if (canvas.length === 0) throw new Error("a canvas has a page");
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

const bytes = (s: string) => new TextEncoder().encode(s).length;

// canvasProblem says, in a line for the person drawing, why the hub
// would refuse the canvas, or answers nothing where it keeps it.
export function canvasProblem(
  canvas: readonly CanvasPage[],
): string | undefined {
  if (canvas.length > MAX_CANVAS_PAGES)
    return `A canvas has at most ${MAX_CANVAS_PAGES} pages.`;
  for (const page of canvas) {
    const kept = page.elements.filter((e) => !e.isDeleted);
    if (kept.length > MAX_PAGE_ELEMENTS)
      return `A page has at most ${MAX_PAGE_ELEMENTS} elements.`;
    if (kept.some((e) => bytes(JSON.stringify(e)) > MAX_ELEMENT_BYTES))
      return `One drawing is over ${MAX_ELEMENT_BYTES >> 10} KiB: draw it in smaller strokes.`;
  }
  if (bytes(encodeCanvas(canvas)) > MAX_CANVAS_BYTES)
    return `The canvas is over ${MAX_CANVAS_BYTES >> 10} KiB. Remove something to draw more.`;
  return undefined;
}

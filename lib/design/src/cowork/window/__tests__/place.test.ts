import { describe, expect, it } from "vitest";

import { type Box, placeWindow } from "../place";

const box = (left: number, top: number, width: number, height: number) => ({
  left,
  top,
  right: left + width,
  bottom: top + height,
});
const size = { width: 368, height: 300 };
const covers = (at: { left: number; top: number }, what: Box) =>
  at.left < what.right &&
  at.left + size.width > what.left &&
  at.top < what.bottom &&
  at.top + size.height > what.top;

describe("where the small window goes", () => {
  const line = box(324, 400, 560, 40);

  it("stands in the space beside the column, level with what was pressed", () => {
    const column = box(260, 0, 648, 2000);
    const at = placeWindow(line, column, size, { width: 1440, height: 900 });
    expect(at.top).toBe(400);
    expect(covers(at, column)).toBe(false);
  });

  it("goes under what was pressed where nothing beside it is wide enough", () => {
    const column = box(260, 0, 648, 2000);
    const view = { width: 1200, height: 900 };
    const at = placeWindow(line, column, size, view);
    expect(at.top).toBeGreaterThanOrEqual(line.bottom);
    expect(at.left).toBe(line.left);
    expect(covers(at, line)).toBe(false);
  });

  it("goes over what was pressed at the foot of the screen, and never on it", () => {
    const column = box(260, 0, 648, 2000);
    const low = box(324, 820, 560, 40);
    const at = placeWindow(low, column, size, { width: 1200, height: 900 });
    expect(at.top + size.height).toBeLessThanOrEqual(low.top);
    expect(covers(at, low)).toBe(false);
  });

  it("stays on the screen beside a line at its foot, or one scrolled away", () => {
    const column = box(260, -900, 648, 2000);
    const view = { width: 1440, height: 900 };
    const low = placeWindow(box(324, 860, 560, 40), column, size, view);
    expect(low.top + size.height).toBeLessThanOrEqual(view.height);
    const gone = placeWindow(box(324, -500, 560, 40), column, size, view);
    expect(gone.top).toBeGreaterThanOrEqual(0);
  });

  it("is no taller than the room it has", () => {
    const tall = { width: 368, height: 2000 };
    const view = { width: 1200, height: 900 };
    const at = placeWindow(line, box(260, 0, 648, 2000), tall, view);
    expect(at.top + at.maxHeight).toBeLessThanOrEqual(view.height);
  });
});

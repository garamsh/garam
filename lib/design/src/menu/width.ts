// The column's width in pixels: what it opens at, and how far a person
// may take it either way.
export const MENU_WIDTH = { start: 300, least: 240, most: 480, step: 16 };

// The cookie a server reads the width from, to draw the column at it
// from the start.
export const MENU_WIDTH_COOKIE = "garam_menu_width";

// A kept width as it was written; anything else is the start.
export function menuWidth(kept: string | null | undefined): number {
  const width = Number(kept);
  return Number.isInteger(width) &&
    width >= MENU_WIDTH.least &&
    width <= MENU_WIDTH.most
    ? width
    : MENU_WIDTH.start;
}

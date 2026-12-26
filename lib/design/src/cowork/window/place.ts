// A box on the screen, as getBoundingClientRect has it.
export interface Box {
  left: number;
  right: number;
  top: number;
  bottom: number;
}

export interface Placed {
  left: number;
  top: number;
  // How tall the window may be there; what is over it scrolls.
  maxHeight: number;
}

// The space between the window and the text, what was pressed and the
// edges of the screen.
const GAP = 16;

const within = (at: number, least: number, most: number) =>
  Math.max(least, Math.min(at, most));

// Where the small window goes on a screen of `view`: in the empty space
// at the right of `column`, level with what was pressed, or under what
// was pressed where that space is too narrow for it. With no room under
// either it goes over what was pressed, which it never covers.
export function placeWindow(
  pressed: Box,
  column: Box,
  size: { width: number; height: number },
  view: { width: number; height: number },
): Placed {
  const beside = Math.max(column.right, pressed.right) + GAP;
  if (beside + size.width + GAP <= view.width) {
    const maxHeight = view.height - 2 * GAP;
    const height = Math.min(size.height, maxHeight);
    return {
      left: beside,
      top: within(pressed.top, GAP, view.height - height - GAP),
      maxHeight,
    };
  }
  const left = within(pressed.left, GAP, view.width - size.width - GAP);
  const under = view.height - pressed.bottom - 2 * GAP;
  const over = pressed.top - 2 * GAP;
  if (size.height <= under || under >= over)
    return { left, top: pressed.bottom + GAP, maxHeight: Math.max(under, 0) };
  return {
    left,
    top: pressed.top - GAP - Math.min(size.height, over),
    maxHeight: over,
  };
}

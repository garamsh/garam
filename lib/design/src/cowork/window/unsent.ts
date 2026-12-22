import { useState } from "react";

// What was being written in a window that closed, by what it was written
// about, until it is sent or emptied.
const unsent = new Map<string, string>();

// The text of a box in a small window: closed and opened again, the
// window holds what was being written in it. `about` names what the box
// is for, so each has its own.
export function useUnsent(about: string): [string, (text: string) => void] {
  const [, redraw] = useState(0);
  return [
    unsent.get(about) ?? "",
    (text) => {
      if (text) unsent.set(about, text);
      else unsent.delete(about);
      redraw((n) => n + 1);
    },
  ];
}

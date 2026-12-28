import type { MouseEvent } from "react";

// A table's row opens its thing when pressed anywhere but on a control of
// its own. A pseudo-element stretched over the row cannot do this: WebKit
// does not position against a table row, so every row's would cover the
// whole table and the last one would take each press.
export function rowPress(open: () => void) {
  return (event: MouseEvent<HTMLElement>) => {
    const target = event.target as Element;
    // A menu drawn outside the row still reaches it through React.
    if (!event.currentTarget.contains(target)) return;
    if (target.closest("a, button, input, label")) return;
    open();
  };
}

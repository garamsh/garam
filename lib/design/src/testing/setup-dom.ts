import "@testing-library/jest-dom/vitest";

import { configure } from "@testing-library/react";
import { vi } from "vitest";

// jsdom says its window never has the focus, under which a toast's time
// stands still.
document.hasFocus = () => true;

// jsdom ships no `matchMedia`; the sidebar's breakpoint hook needs one.
vi.stubGlobal("matchMedia", (query: string) => ({
  matches: false,
  media: query,
  addEventListener: () => {},
  removeEventListener: () => {},
}));

// jsdom implements neither pointer capture nor `scrollIntoView`; the
// Radix menu and select primitives call both while opening.
Element.prototype.hasPointerCapture = () => false;
Element.prototype.setPointerCapture = () => {};
Element.prototype.releasePointerCapture = () => {};
Element.prototype.scrollIntoView = () => {};

// A wait gives up with its test, at Vitest's 5 s per-test budget,
// rather than at Testing Library's own 1 s, as console's setup has it.
configure({ asyncUtilTimeout: 5_000 });

// jsdom lays nothing out, so nothing resizes: the command list and the
// scrolling rows only need a `ResizeObserver` to exist.
vi.stubGlobal(
  "ResizeObserver",
  class {
    observe() {}
    unobserve() {}
    disconnect() {}
  },
);

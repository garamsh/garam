import { configure } from "@testing-library/react";
import { afterAll } from "vitest";

// A wait gives up with its test, at Vitest's 5 s per-test budget, rather
// than at Testing Library's own 1 s, as lib/design's setup has it.
configure({ asyncUtilTimeout: 5_000 });

// @wailsio/runtime's drag.js starts a window.setInterval when it is
// imported and clears it only from inside its own callback, 50ms later.
// A test file that finishes sooner has its jsdom window torn down first,
// and the tick then throws "window is not defined" as an unhandled error
// that fails the whole run. Clearing the intervals a file left running,
// before its environment goes away, removes that race.
const intervals = new Set<number>();
const setInterval = window.setInterval.bind(window);
const clearInterval = window.clearInterval.bind(window);

window.setInterval = ((...args: Parameters<typeof window.setInterval>) => {
  const id = setInterval(...args);
  intervals.add(id);
  return id;
}) as typeof window.setInterval;

window.clearInterval = ((id?: number) => {
  if (id !== undefined) intervals.delete(id);
  clearInterval(id);
}) as typeof window.clearInterval;

afterAll(() => {
  for (const id of intervals) clearInterval(id);
  intervals.clear();
});

// jsdom says its window never has the focus, under which a toast's time
// stands still.
if (typeof document !== "undefined") document.hasFocus = () => true;

// jsdom has no matchMedia, which the app's toaster asks for the screen's
// width. A test that needs another answer stubs its own over this one.
window.matchMedia ??= (media: string) =>
  ({
    matches: false,
    media,
    addEventListener: () => undefined,
    removeEventListener: () => undefined,
  }) as unknown as MediaQueryList;

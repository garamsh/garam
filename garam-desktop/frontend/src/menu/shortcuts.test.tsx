import { cleanup, fireEvent, render } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { useShortcuts } from "./shortcuts";

afterEach(cleanup);

function Screen({ close, held }: { close: () => void; held: boolean }) {
  useShortcuts({ w: close });
  return held ? <div data-holds-shortcuts="" /> : null;
}

test("a chord does nothing while something holds the shortcuts", () => {
  const close = vi.fn();
  const { rerender } = render(<Screen close={close} held />);

  // The window's own meaning, closing it, is kept from running too.
  expect(fireEvent.keyDown(window, { key: "w", ctrlKey: true })).toBe(false);
  expect(close).not.toHaveBeenCalled();

  rerender(<Screen close={close} held={false} />);
  fireEvent.keyDown(window, { key: "w", ctrlKey: true });
  expect(close).toHaveBeenCalledOnce();
});

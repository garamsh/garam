import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
} from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";

import { TitleHints } from "../title-hints";

afterEach(() => {
  vi.useRealTimers();
  cleanup();
});

it("draws a title as a tooltip and keeps the element named meanwhile", () => {
  vi.useFakeTimers();
  render(
    <>
      <button type="button" title="Settings" />
      <p>elsewhere</p>
      <TitleHints />
    </>,
  );
  const button = screen.getByRole("button", { name: "Settings" });

  fireEvent.pointerOver(button);
  expect(button.getAttribute("title")).toBeNull();
  expect(button.getAttribute("aria-label")).toBe("Settings");
  act(() => vi.advanceTimersByTime(500));
  expect(screen.getByRole("tooltip").textContent).toBe("Settings");

  fireEvent.pointerOut(button, {
    relatedTarget: screen.getByText("elsewhere"),
  });
  expect(screen.queryByRole("tooltip")).toBeNull();
  expect(button.getAttribute("title")).toBe("Settings");
  expect(button.getAttribute("aria-label")).toBeNull();
});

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

it("keeps the title of a named element as its description", () => {
  render(
    <>
      <button type="button" title="Removes it for everyone">
        Delete
      </button>
      <TitleHints />
    </>,
  );
  const button = screen.getByRole("button", { name: "Delete" });

  fireEvent.focusIn(button);
  expect(button.getAttribute("title")).toBeNull();
  expect(button.getAttribute("aria-label")).toBeNull();
  const id = button.getAttribute("aria-describedby") ?? "";
  expect(document.getElementById(id)?.textContent).toBe(
    "Removes it for everyone",
  );

  fireEvent.focusOut(button);
  expect(button.getAttribute("aria-describedby")).toBeNull();
  expect(document.getElementById(id)).toBeNull();
});

it("leaves the name a label or an image gives", () => {
  render(
    <>
      <label htmlFor="name">Name</label>
      <input id="name" title="Shown to the team" />
      <button type="button" title="Open the profile">
        <img alt="Ada" />
      </button>
      <TitleHints />
    </>,
  );
  for (const element of [
    screen.getByRole("textbox", { name: "Name" }),
    screen.getByRole("button", { name: "Ada" }),
  ]) {
    fireEvent.focusIn(element);
    expect(element.getAttribute("aria-label")).toBeNull();
    expect(element.getAttribute("aria-describedby")).not.toBeNull();
    fireEvent.focusOut(element);
  }
});

import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { madeIn } from "../made";
import { PanelFrame } from "../panel";

afterEach(() => {
  cleanup();
  localStorage.clear();
  vi.restoreAllMocks();
  delete (HTMLElement.prototype as { clientWidth?: number }).clientWidth;
});

// How wide what the panel stands in is, which jsdom does not lay out.
function stage(width: number) {
  Object.defineProperty(HTMLElement.prototype, "clientWidth", {
    configurable: true,
    get: () => width,
  });
}

const edge = () => screen.getByRole("separator", { name: "width" });
const width = () => Number(edge().getAttribute("aria-valuenow"));
const frame = () => <PanelFrame resizeLabel="width">said</PanelFrame>;

test("the panel is 400 wide until its edge is dragged, and keeps what was dragged", () => {
  const first = render(frame());
  expect(width()).toBe(400);

  fireEvent.pointerDown(edge(), { button: 0, clientX: 1000 });
  fireEvent.pointerMove(edge(), { clientX: 900 });
  fireEvent.pointerUp(edge());
  // A pointer that moves with no button held drags nothing.
  fireEvent.pointerMove(edge(), { clientX: 100 });
  expect(width()).toBe(500);

  first.unmount();
  render(frame());
  expect(width()).toBe(500);
});

test("the arrow keys move the edge, within its limits", () => {
  render(frame());

  fireEvent.keyDown(edge(), { key: "ArrowLeft" });
  expect(width()).toBe(416);
  for (let i = 0; i < 20; i++) {
    fireEvent.keyDown(edge(), { key: "ArrowRight" });
  }
  expect(width()).toBe(320);
});

// A window of 1024 or 1280, less a left menu dragged 240 to 480 wide.
test.each([
  { window: 1024, menu: 240, shown: 600, over: true },
  { window: 1024, menu: 300, shown: 600, over: true },
  { window: 1024, menu: 480, shown: 544, over: true },
  { window: 1280, menu: 240, shown: 560, over: false },
  { window: 1280, menu: 300, shown: 500, over: false },
  { window: 1280, menu: 480, shown: 320, over: false },
])(
  "in a $window window beside a $menu menu a panel kept 600 wide leaves the chat 480 or stands over it",
  ({ window, menu, shown, over }) => {
    localStorage.setItem("garam-chat-panel-width", "600");
    stage(window - menu);
    render(frame());

    expect(width()).toBe(shown);
    const panel = edge().parentElement!;
    expect(panel.classList.contains("absolute")).toBe(over);
    if (!over) expect(window - menu - shown).toBeGreaterThanOrEqual(480);
  },
);

test("a width the window holds back comes back when the window widens", () => {
  localStorage.setItem("garam-chat-panel-width", "600");
  stage(980);
  const narrow = render(frame());
  expect(width()).toBe(500);
  // Widening past what there is room for keeps nothing new.
  fireEvent.keyDown(edge(), { key: "ArrowLeft" });
  expect(localStorage.getItem("garam-chat-panel-width")).toBe("600");

  narrow.unmount();
  stage(1600);
  render(frame());
  expect(width()).toBe(600);
});

test("what was made is the bot's linked pages and files, newest message first, a page once", () => {
  const made = madeIn(
    [
      { id: "1", sender: "me", sentAt: "1", text: "[Mine](node:m)" },
      {
        id: "2",
        sender: "bot",
        sentAt: "2",
        text: "See [Notes](node:a) and [@Sam](person:s).",
      },
      {
        id: "3",
        sender: "bot",
        sentAt: "3",
        text: "",
        files: [{ name: "a.csv" }],
      },
      {
        id: "4",
        sender: "bot",
        sentAt: "4",
        text: "[Notes, fixed](node:a)",
        files: [{ name: "b.csv" }],
      },
    ],
    "bot",
  );

  expect(made).toEqual([
    { kind: "page", id: "a", name: "Notes, fixed", at: "4" },
    { kind: "file", name: "b.csv", at: "4", message: "4", index: 0 },
    { kind: "file", name: "a.csv", at: "3", message: "3", index: 0 },
  ]);
});

// Last: a width that could not be stored is held for the whole visit.
test("a width the storage refuses holds for the visit", () => {
  vi.spyOn(Storage.prototype, "setItem").mockImplementation(() => {
    throw new DOMException("full", "QuotaExceededError");
  });
  const first = render(frame());
  fireEvent.keyDown(edge(), { key: "ArrowLeft" });
  expect(width()).toBe(416);

  first.unmount();
  render(frame());
  expect(width()).toBe(416);
  expect(localStorage.getItem("garam-chat-panel-width")).toBeNull();
});

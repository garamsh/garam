import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";

import { madeIn } from "../made";
import { PanelFrame } from "../panel";

afterEach(() => {
  cleanup();
  localStorage.clear();
});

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

test("what was made is the bot's linked pages and files, newest message first, a page once", () => {
  const made = madeIn(
    [
      { sender: "me", sentAt: "1", text: "[Mine](node:m)" },
      {
        sender: "bot",
        sentAt: "2",
        text: "See [Notes](node:a) and [@Sam](person:s).",
      },
      { sender: "bot", sentAt: "3", text: "", files: [{ name: "a.csv" }] },
      {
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
    { kind: "file", name: "b.csv", at: "4" },
    { kind: "file", name: "a.csv", at: "3" },
  ]);
});

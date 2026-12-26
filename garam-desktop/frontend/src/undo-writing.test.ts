import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { undoWriting } from "./undo-writing";

const command = vi.fn();
let stop: () => void;

beforeEach(() => {
  document.execCommand = command;
  stop = undoWriting(window);
});
afterEach(() => {
  stop();
  command.mockReset();
});

function press(init: KeyboardEventInit) {
  const e = new KeyboardEvent("keydown", {
    bubbles: true,
    cancelable: true,
    ...init,
  });
  document.body.dispatchEvent(e);
  return e;
}

describe("Ctrl+Z in the app's window", () => {
  it("takes back writing, and with Shift writes it again", () => {
    expect(press({ key: "z", ctrlKey: true }).defaultPrevented).toBe(true);
    expect(command.mock.calls).toEqual([["undo"]]);
    press({ key: "Z", ctrlKey: true, shiftKey: true });
    expect(command.mock.calls).toEqual([["undo"], ["redo"]]);
  });

  // A page's own listener may be added after this one, on the window too.
  it("is left alone where the page took back something else", () => {
    const own = (e: Event) => e.preventDefault();
    window.addEventListener("keydown", own);
    press({ key: "z", ctrlKey: true });
    window.removeEventListener("keydown", own);
    expect(command).not.toHaveBeenCalled();
    press({ key: "z", ctrlKey: true });
    expect(command).toHaveBeenCalledTimes(1);
  });

  it("is that key alone", () => {
    press({ key: "z" });
    press({ key: "y", ctrlKey: true });
    press({ key: "z", ctrlKey: true, altKey: true });
    expect(command).not.toHaveBeenCalled();
  });

  it("does nothing after a key that something kept to itself", () => {
    const keep = (e: Event) => e.stopPropagation();
    document.body.addEventListener("keydown", keep);
    press({ key: "z", ctrlKey: true });
    document.body.removeEventListener("keydown", keep);
    press({ key: "a" });
    expect(command).not.toHaveBeenCalled();
  });
});

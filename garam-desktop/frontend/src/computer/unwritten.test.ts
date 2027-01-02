import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { RELEASED_EVERY, reportUnwritten } from "./unwritten";

let held = false;
let hears: () => void = () => {};
let told: boolean[] = [];
let stop: () => void = () => {};

const fire = (type: string, on: EventTarget = window) =>
  on.dispatchEvent(new Event(type, { bubbles: true }));

beforeEach(() => {
  vi.useFakeTimers();
  held = false;
  told = [];
  stop = reportUnwritten(
    () => held,
    (f) => {
      hears = f;
      return () => {};
    },
    (_, holds) => told.push(holds),
  );
});
afterEach(() => {
  stop();
  vi.useRealTimers();
  document.body.replaceChildren();
});

const line = () => {
  const el = document.createElement("div");
  el.setAttribute("contenteditable", "true");
  el.tabIndex = 0;
  document.body.append(el);
  return el;
};

describe("what the app is told of unwritten writing", () => {
  it("says at first that there is none", () => {
    expect(told).toEqual([false]);
  });

  it("holds as the cursor enters a line, before anything is typed", () => {
    const el = line();
    el.focus();
    expect(told).toEqual([false, true]);
    el.blur();
    vi.runOnlyPendingTimers();
    expect(told).toEqual([false, true, false]);
  });

  it("does not hold for a text box that closing writes nothing of", () => {
    const box = document.createElement("textarea");
    document.body.append(box);
    box.focus();
    expect(told).toEqual([false]);
  });

  it("holds as writing comes to be held, and lets go once it is kept", () => {
    held = true;
    hears();
    expect(told).toEqual([false, true]);
    held = false;
    vi.advanceTimersByTime(RELEASED_EVERY);
    expect(told).toEqual([false, true, false]);
  });

  it("holds from a press until what the press did is seen", () => {
    fire("pointerdown");
    expect(told).toEqual([false, true]);
    fire("pointerup");
    // The click's handler runs here.
    held = true;
    vi.advanceTimersByTime(0);
    expect(told).toEqual([false, true]);
  });

  it("holds through a drag, whose pointer the browser takes away", () => {
    fire("pointerdown");
    fire("dragstart");
    fire("pointercancel");
    vi.advanceTimersByTime(RELEASED_EVERY);
    expect(told).toEqual([false, true]);
    fire("dragend");
    vi.advanceTimersByTime(0);
    expect(told).toEqual([false, true, false]);
  });

  it("hears a press that the page stops from spreading", () => {
    const el = line();
    el.addEventListener("pointerdown", (e) => e.stopPropagation());
    fire("pointerdown", el);
    expect(told).toEqual([false, true]);
  });
});

import { describe, expect, it } from "vitest";

import { refuseDrop } from "./refuse-drop";

// A drag of the given types over the window, taken or not before it
// reaches the window.
function over(types: string[], taken = false) {
  const data = { types, dropEffect: "copy" };
  const e = new Event("dragover", { bubbles: true, cancelable: true });
  Object.defineProperty(e, "dataTransfer", { value: data });
  if (taken) e.preventDefault();
  document.body.dispatchEvent(e);
  return { refused: e.defaultPrevented, effect: data.dropEffect };
}

describe("a drag nothing takes", () => {
  it("is refused where the engine would open it in the app's place", () => {
    const stop = refuseDrop(window);
    expect(over(["text/uri-list"])).toEqual({ refused: true, effect: "none" });
    expect(over(["Files"])).toEqual({ refused: true, effect: "none" });
    expect(over(["text/plain"])).toEqual({ refused: false, effect: "copy" });
    stop();
  });

  it("is left to whatever took it", () => {
    const stop = refuseDrop(window);
    expect(over(["Files"], true).effect).toBe("copy");
    stop();
  });
});

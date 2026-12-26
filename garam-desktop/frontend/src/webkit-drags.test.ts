import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { mendDrags } from "./webkit-drags";

let stop = () => {};
afterEach(() => {
  stop();
  document.body.innerHTML = "";
});

function page(x11 = true) {
  stop = mendDrags(window, x11);
  document.body.innerHTML =
    '<p contenteditable="true">words</p><a href="/">a link</a>';
  const words = document.querySelector("p")!;
  const ended = vi.fn();
  words.addEventListener("dragend", ended);
  return { words, link: document.querySelector("a")!, ended };
}

function send(to: EventTarget, type: string, data?: object) {
  const e = new Event(type, { bubbles: true, cancelable: true });
  if (data) Object.defineProperty(e, "dataTransfer", { value: data });
  to.dispatchEvent(e);
  return e;
}
const carried = (effectAllowed = "uninitialized", types = ["text/plain"]) => ({
  effectAllowed,
  dropEffect: "move",
  types,
  setData: (type: string) => types.push(type),
});
const escape = (to: EventTarget) =>
  to.dispatchEvent(
    new KeyboardEvent("keydown", { key: "Escape", bubbles: true }),
  );

describe("a drag that ended nowhere", () => {
  it("is told to what it began on, once the pointer is back", () => {
    const { words, ended } = page();
    send(words, "dragstart", carried());
    send(words, "dragover", carried());
    send(document.body, "pointermove");
    send(document.body, "pointermove");
    expect(ended).toHaveBeenCalledTimes(1);
  });

  it("is not over at the one move told after it began", () => {
    const { words, ended } = page();
    send(words, "dragstart", carried());
    send(document.body, "pointermove");
    expect(ended).not.toHaveBeenCalled();
    send(document.body, "pointerdown");
    expect(ended).toHaveBeenCalledTimes(1);
  });

  it("is told no second time where the engine told it", () => {
    const { words, ended } = page();
    send(words, "dragstart", carried());
    send(words, "dragover", carried());
    send(words, "dragend");
    send(document.body, "pointermove");
    expect(ended).toHaveBeenCalledTimes(1);
  });
});

describe("Escape during a drag", () => {
  it("ends it, and what is let go then lands nowhere", () => {
    const { words, ended } = page();
    const dropped = vi.fn();
    words.addEventListener("drop", dropped);
    send(words, "dragstart", carried());
    send(words, "dragover", carried());
    escape(words);
    expect(ended).toHaveBeenCalledTimes(1);
    const data = carried();
    expect(send(words, "dragover", data).defaultPrevented).toBe(true);
    expect(data.dropEffect).toBe("none");
    expect(send(words, "drop", carried()).defaultPrevented).toBe(true);
    expect(dropped).not.toHaveBeenCalled();
  });

  it("does not hold back the next drag", () => {
    const { words } = page();
    send(words, "dragstart", carried());
    send(words, "dragover", carried());
    escape(words);
    send(words, "dragstart", carried());
    const dropped = vi.fn();
    words.addEventListener("drop", dropped);
    send(words, "drop", carried());
    expect(dropped).toHaveBeenCalledTimes(1);
  });

  it("is the page's own key where nothing is dragged", () => {
    const { words } = page();
    const key = vi.fn();
    words.addEventListener("keydown", key);
    escape(words);
    expect(key).toHaveBeenCalledTimes(1);
  });
});

describe("what a drag may do", () => {
  const allowed = (from: Element, effect?: string) => {
    const data = carried(effect);
    send(from, "dragstart", data);
    return data.effectAllowed;
  };

  it("is one thing on X11, where a drop with a choice never ends", () => {
    const { words, link } = page();
    expect(allowed(words)).toBe("move");
    expect(allowed(words, "copyMove")).toBe("move");
    expect(allowed(words, "copy")).toBe("copy");
    expect(allowed(link)).toBe("copy");
  });

  it("is as it was elsewhere", () => {
    const { words } = page(false);
    expect(allowed(words)).toBe("uninitialized");
  });

  it("stays that one thing where a copy is asked for", () => {
    const { words } = page();
    const data = { effectAllowed: "move", dropEffect: "copy" };
    send(words, "dragover", data);
    expect(data.dropEffect).toBe("move");
  });
});

describe("a drag that a screen gave nothing to carry", () => {
  it("carries something, so that the engine says where it is", () => {
    const { words } = page();
    const data = carried("move", []);
    send(words, "dragstart", data);
    expect(data.types).toEqual(["application/x-garam-drag"]);
  });

  it("is no other one", () => {
    const { words } = page();
    const data = carried("move", ["application/x-garam-line"]);
    send(words, "dragstart", data);
    expect(data.types).toEqual(["application/x-garam-line"]);
  });
});

describe("a drag that comes over another element", () => {
  // jsdom has no DragEvent.
  class Drag extends MouseEvent {
    dataTransfer: DataTransfer | null;
    constructor(type: string, init: DragEventInit) {
      super(type, init);
      this.dataTransfer = init.dataTransfer ?? null;
    }
  }
  const enter = (to: Element) => {
    const dataTransfer = carried() as unknown as DataTransfer;
    const e = new Drag("dragenter", {
      bubbles: true,
      cancelable: true,
      clientY: 7,
      dataTransfer,
    });
    to.dispatchEvent(e);
    return e.defaultPrevented;
  };
  beforeEach(() => vi.stubGlobal("DragEvent", Drag));
  afterEach(() => vi.unstubAllGlobals());

  it("is taken at once by what takes it over itself", () => {
    const { words, link } = page();
    const at: number[] = [];
    words.addEventListener("dragover", (e) => {
      at.push(e.clientY);
      e.preventDefault();
    });
    expect(enter(words)).toBe(true);
    expect(at).toEqual([7]);
    expect(enter(link)).toBe(false);
  });
});

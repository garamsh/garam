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

  it("is not over at that move where it comes late", () => {
    const { words, ended } = page();
    send(words, "dragstart", carried());
    send(words, "dragover", carried());
    send(document.body, "pointermove");
    expect(ended).not.toHaveBeenCalled();
    send(document.body, "pointermove");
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

  it.each(["X11", "Wayland"])("is one thing on %s", (screen) => {
    const { words, link } = page(screen === "X11");
    expect(allowed(words)).toBe("move");
    expect(allowed(words, "copyMove")).toBe("move");
    expect(allowed(words, "copy")).toBe("copy");
    expect(allowed(link)).toBe("copy");
  });

  it("stays that one thing where a copy is asked for", () => {
    const { words } = page();
    const data = { effectAllowed: "move", dropEffect: "copy" };
    send(words, "dragover", data);
    expect(data.dropEffect).toBe("move");
  });
});

describe("the keys a drag is told with", () => {
  const key = (type: string, name: string) =>
    window.dispatchEvent(new KeyboardEvent(type, { key: name, ctrlKey: true }));
  const told = (to: Element, type: string) => {
    let was: MouseEvent | undefined;
    to.addEventListener(type, (e) => (was = e as MouseEvent), { once: true });
    const e = new MouseEvent(type, {
      bubbles: true,
      cancelable: true,
      ...{ ctrlKey: true, altKey: true },
    });
    Object.defineProperty(e, "dataTransfer", { value: carried() });
    to.dispatchEvent(e);
    return { ctrl: was!.ctrlKey, alt: was!.altKey };
  };

  it.each(["dragenter", "dragover", "drop"])(
    "are those held, at a %s on Wayland",
    (type) => {
      const { words } = page(false);
      words.addEventListener("dragenter", (e) => e.preventDefault());
      key("keydown", "Control");
      expect(told(words, type)).toEqual({ ctrl: true, alt: false });
      key("keyup", "Control");
      expect(told(words, type)).toEqual({ ctrl: false, alt: false });
    },
  );

  it("are those the pointer was last told with, where a key went unheard", () => {
    const { words } = page(false);
    key("keydown", "Control");
    key("keydown", "Alt");
    expect(told(words, "dragover")).toEqual({ ctrl: true, alt: true });
    words.dispatchEvent(new MouseEvent("mousedown", { bubbles: true }));
    expect(told(words, "dragover")).toEqual({ ctrl: false, alt: false });
  });

  it("are the engine's on X11, where no key is told during a drag", () => {
    const { words } = page();
    expect(told(words, "dragover")).toEqual({ ctrl: true, alt: true });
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

describe("the first press after a drag", () => {
  const press = (to: EventTarget) =>
    to.dispatchEvent(
      new MouseEvent("mousedown", {
        bubbles: true,
        cancelable: true,
        ...{ buttons: 1, clientX: 7, clientY: 9, ctrlKey: true },
      }),
    );
  function heard(to: Element) {
    const told = vi.fn();
    for (const type of ["pointerdown", "mousedown"])
      to.addEventListener(type, (e) => told(type, e));
    return () => told.mock.calls.map(([type]) => type as string);
  }

  it("is told as a pointerdown too, where it was made", () => {
    const { words } = page();
    const told = heard(words);
    let at: PointerEvent | undefined;
    words.addEventListener("pointerdown", (e) => (at = e));
    // What takes a pointerdown before a drag leaves it no mousedown.
    send(words, "pointerdown");
    send(words, "dragstart", carried());
    press(words);
    expect(told()).toEqual(["pointerdown", "pointerdown", "mousedown"]);
    expect(at).toMatchObject({ clientX: 7, clientY: 9, ctrlKey: true });
    expect(at).toMatchObject({ pointerType: "mouse", isPrimary: true });
  });

  it("is told no second time where the engine told it", () => {
    const { words } = page();
    const told = heard(words);
    send(words, "pointerdown");
    press(words);
    press(words);
    expect(told()).toEqual(["pointerdown", "mousedown", "mousedown"]);
  });

  it("is told no further where the pointerdown is taken", () => {
    const { words } = page();
    const told = heard(words);
    words.addEventListener("pointerdown", (e) => e.preventDefault());
    press(words);
    expect(told()).toEqual(["pointerdown"]);
  });
});

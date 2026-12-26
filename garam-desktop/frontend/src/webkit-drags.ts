const OWN: Record<string, "ctrlKey" | "altKey" | undefined> = {
  Control: "ctrlKey",
  Alt: "altKey",
};

// What WebKitGTK leaves out of a drag, made up for so that a screen may
// rely on what the standard says. It tells the page nothing of a drag
// that ended nowhere, nor where one is that carries nothing. Where one
// comes over another element it asks with dragenter alone, and one let
// go there lands nowhere unless that was taken. The first press after a
// drag has a mousedown and no pointerdown. On X11 GTK takes no Escape
// during a drag, and the drop of one that may do more than one thing
// never ends: the words that were dragged stay drawn over the window.
// On Wayland a drag is told with the keys of the last key event, so a
// Ctrl that was let go long before would copy the words.
export function mendDrags(target: Window, x11: boolean) {
  let source: EventTarget | null = null;
  // Set once the drag was over the window.
  let under = false;
  // WebKitGTK tells one move of the pointer after a drag began, at times
  // once the drag is over the window already.
  let moved = false;
  let givenUp = false;

  const end = () => {
    const from = source;
    source = null;
    from?.dispatchEvent(
      new Event("dragend", { bubbles: true, cancelable: true }),
    );
  };
  const start = (e: DragEvent) => {
    under = moved = givenUp = false;
    if (e.defaultPrevented) return;
    source = e.target;
    const data = e.dataTransfer!;
    if (!data.types.length) data.setData("application/x-garam-drag", "");
    if (/^(move|copy|link|none)$/.test(data.effectAllowed)) return;
    const from =
      e.target instanceof Element ? e.target : (e.target as Node).parentElement;
    data.effectAllowed = from?.closest(
      '[contenteditable="true"], input, textarea, [draggable="true"]',
    )
      ? "move"
      : "copy";
  };
  const refused = (e: DragEvent) => {
    if (!givenUp) return false;
    e.preventDefault();
    e.stopImmediatePropagation();
    e.dataTransfer!.dropEffect = "none";
    return true;
  };
  const held = { ctrlKey: false, altKey: false };
  const note = (e: MouseEvent | KeyboardEvent) => {
    held.ctrlKey = e.ctrlKey;
    held.altKey = e.altKey;
    // A key's own event tells how it was before.
    const own = "key" in e && OWN[e.key];
    if (own) held[own] = e.type === "keydown";
  };
  const settleKeys = (e: DragEvent) => {
    // On X11 no key pressed during a drag has an event.
    if (!x11)
      for (const key of ["ctrlKey", "altKey"] as const)
        if (!held[key]) Object.defineProperty(e, key, { value: false });
  };
  const over = (e: DragEvent) => {
    under = true;
    refused(e);
  };
  // The screens answer dragover, so that is asked at once.
  const enter = (e: DragEvent) => {
    if (e.defaultPrevented) return;
    const { clientX, clientY, screenX, screenY, ctrlKey, shiftKey } = e;
    const asked = new DragEvent("dragover", {
      bubbles: true,
      cancelable: true,
      composed: true,
      dataTransfer: e.dataTransfer,
      ...{ clientX, clientY, screenX, screenY, ctrlKey, shiftKey },
    });
    if (!e.target!.dispatchEvent(asked)) e.preventDefault();
  };
  const drop = (e: DragEvent) => {
    refused(e);
    givenUp = false;
  };
  // A copy asked for by a held Ctrl is let go as the one thing the drag
  // may do. What takes it reads the key.
  const settle = (e: DragEvent) => {
    const data = e.dataTransfer!;
    if (data.effectAllowed === "move" && data.dropEffect === "copy")
      data.dropEffect = "move";
  };
  const key = (e: KeyboardEvent) => {
    if (e.key !== "Escape" || !source || !under) return;
    e.preventDefault();
    e.stopImmediatePropagation();
    givenUp = true;
    end();
  };
  // No pointer event comes while a drag goes on.
  const pointer = (e: PointerEvent) => {
    if (e.type !== "pointerdown" && !(under && moved)) {
      moved = true;
      return;
    }
    givenUp = false;
    end();
  };
  const ended = () => (source = null);
  let told = false;
  const press = (e: Event) => (told = e.type === "pointerdown");
  const pressed = (e: MouseEvent) => {
    if (told) return;
    const { clientX, clientY, screenX, screenY, button, buttons, detail } = e;
    const { ctrlKey, shiftKey, altKey, metaKey } = e;
    const missed = new PointerEvent("pointerdown", {
      bubbles: true,
      cancelable: true,
      composed: true,
      pointerId: 1,
      pointerType: "mouse",
      isPrimary: true,
      ...{ clientX, clientY, screenX, screenY, button, buttons, detail },
      ...{ ctrlKey, shiftKey, altKey, metaKey },
    });
    const taken = !e.target!.dispatchEvent(missed);
    // No mouse event follows a pointerdown that was taken.
    if (taken) e.stopImmediatePropagation();
  };

  const listeners = [
    ...["keydown", "keyup", "pointermove", "mousedown"].map(
      (type) => [type, note, true] as const,
    ),
    ...["dragenter", "dragover", "drop"].map(
      (type) => [type, settleKeys, true] as const,
    ),
    ["dragstart", start, false],
    ["dragenter", enter, false],
    ["dragover", over, true],
    ["dragover", settle, false],
    ["drop", drop, true],
    ["dragend", ended, true],
    ["keydown", key, true],
    ["pointerdown", press, true],
    ["dragstart", press, true],
    ["mousedown", pressed, true],
    ["pointermove", pointer, true],
    ["pointerdown", pointer, true],
  ] as [string, EventListener, boolean][];
  for (const [type, run, first] of listeners)
    target.addEventListener(type, run, first);
  return () => {
    for (const [type, run, first] of listeners)
      target.removeEventListener(type, run, first);
  };
}

// What WebKitGTK leaves out of a drag, made up for so that a screen may
// rely on what the standard says. It tells the page nothing of a drag
// that ended nowhere, nor where one is that carries nothing. Where one
// comes over another element it asks with dragenter alone, and one let
// go there lands nowhere unless that was taken. On X11 GTK takes no
// Escape during a drag, and the drop of one that may do more than one
// thing never ends: the words that were dragged stay drawn over the
// window.
export function mendDrags(target: Window, x11: boolean) {
  let source: EventTarget | null = null;
  // Set once the drag was over the window: WebKitGTK tells one move of
  // the pointer after a drag began.
  let under = false;
  let givenUp = false;

  const end = () => {
    const from = source;
    source = null;
    from?.dispatchEvent(
      new Event("dragend", { bubbles: true, cancelable: true }),
    );
  };
  const start = (e: DragEvent) => {
    under = givenUp = false;
    if (e.defaultPrevented) return;
    source = e.target;
    const data = e.dataTransfer!;
    if (!data.types.length) data.setData("application/x-garam-drag", "");
    if (!x11 || /^(move|copy|link|none)$/.test(data.effectAllowed)) return;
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
    if (x11 && data.effectAllowed === "move" && data.dropEffect === "copy")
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
    if (!under && e.type !== "pointerdown") return;
    givenUp = false;
    end();
  };
  const ended = () => (source = null);

  const listeners = [
    ["dragstart", start, false],
    ["dragenter", enter, false],
    ["dragover", over, true],
    ["dragover", settle, false],
    ["drop", drop, true],
    ["dragend", ended, true],
    ["keydown", key, true],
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

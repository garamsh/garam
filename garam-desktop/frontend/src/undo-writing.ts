// Ctrl+Z takes back writing where nothing on the page took the key for
// something of its own, such as a drag: WebKitGTK does neither by
// itself. The page is asked last, so its own listeners come first.
export function undoWriting(target: Window) {
  const last = (e: KeyboardEvent) => {
    if (e.defaultPrevented) return;
    e.preventDefault();
    document.execCommand(e.shiftKey ? "redo" : "undo");
  };
  const first = (e: KeyboardEvent) => {
    target.removeEventListener("keydown", last);
    if (!e.ctrlKey || e.altKey || e.metaKey || e.isComposing) return;
    if (e.key.toLowerCase() !== "z") return;
    target.addEventListener("keydown", last, { once: true });
  };
  target.addEventListener("keydown", first, true);
  return () => {
    target.removeEventListener("keydown", first, true);
    target.removeEventListener("keydown", last);
  };
}

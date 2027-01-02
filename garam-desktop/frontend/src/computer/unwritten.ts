// Tells the app, as it changes, whether a quit would lose anything: the
// app must answer macOS at once and cannot ask then.

// How often a release is looked for. A hold is told as it begins.
export const RELEASED_EVERY = 500;

// Whether the cursor is in a page's line or title.
const cursorInLine = () =>
  !!document.activeElement?.closest('[contenteditable="true"]');

// Says to `tell` whether writing is held (`holds`, and `onHolding` as
// it comes to be), the cursor is where it is typed, or a pointer or a
// drag is at work, which changes a page with no cursor on it.
export function reportUnwritten(
  holds: () => boolean,
  onHolding: (hears: () => void) => () => void,
  tell: (seq: number, holds: boolean) => void,
): () => void {
  let pressed = false;
  let dragging = false;
  let said: boolean | undefined;
  // A page opened again counts on from the one before it.
  let seq = Date.now();
  const say = () => {
    const now = pressed || dragging || cursorInLine() || holds();
    if (now === said) return;
    said = now;
    tell(++seq, now);
  };
  // What a press or a drag changes is written by handlers that run
  // after these, so the release waits for them.
  const later = (release: () => void) =>
    setTimeout(() => {
      release();
      say();
    });
  const heard: Record<string, () => void> = {
    pointerdown: () => {
      pressed = true;
      // A drag whose source left the page never says it ended.
      dragging = false;
      say();
    },
    pointerup: () => later(() => (pressed = false)),
    pointercancel: () => later(() => (pressed = false)),
    dragstart: () => {
      dragging = true;
      say();
    },
    dragend: () => later(() => (dragging = false)),
    drop: () => later(() => (dragging = false)),
    focusin: say,
    // Where the focus goes is known once it got there.
    focusout: () => later(() => {}),
  };
  for (const [type, hear] of Object.entries(heard))
    addEventListener(type, hear, true);
  const off = onHolding(say);
  const every = setInterval(say, RELEASED_EVERY);
  say();
  return () => {
    off();
    clearInterval(every);
    for (const [type, hear] of Object.entries(heard))
      removeEventListener(type, hear, true);
  };
}

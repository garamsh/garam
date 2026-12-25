import { type KeyboardEvent, useEffect, useRef } from "react";

// What a right-hand panel does with focus and Escape: focus moves into
// it as it opens and as what it shows changes, and back to what opened
// it as it closes, where the panel held it; Escape closes it. One that
// stands there as a chat is opened leaves the focus in the box being
// written in.
export function usePanelKeys(close: () => void, view = "") {
  const ref = useRef<HTMLElement>(null);
  useEffect(() => {
    const at = ref.current!;
    const opener =
      document.activeElement instanceof HTMLElement
        ? document.activeElement
        : null;
    if (!document.activeElement?.matches("input, textarea")) at.focus();
    return () => {
      const now = document.activeElement;
      if (
        opener?.isConnected &&
        (!now || now === document.body || at.contains(now))
      ) {
        opener.focus();
      }
    };
  }, []);
  // What held the focus may be gone with the view left behind.
  const shown = useRef(view);
  useEffect(() => {
    if (shown.current === view) return;
    shown.current = view;
    ref.current?.focus();
  }, [view]);
  const onKeyDown = (event: KeyboardEvent<HTMLElement>) => {
    // An Escape that cancels an input method's composition is the input
    // method's; one in a field or in a dialog the panel opened is
    // theirs.
    if (
      event.key !== "Escape" ||
      event.nativeEvent.isComposing ||
      event.keyCode === 229
    ) {
      return;
    }
    const target = event.target as HTMLElement;
    if (
      !event.currentTarget.contains(target) ||
      target.closest("input, textarea, select, [contenteditable]")
    ) {
      return;
    }
    event.preventDefault();
    close();
  };
  return { ref, onKeyDown };
}

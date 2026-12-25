import { type KeyboardEvent, useEffect, useRef } from "react";

// What a right-hand panel does with focus and Escape: focus moves into
// it as it opens, and back to what opened it as it closes, where the
// panel held it; Escape closes it.
export function usePanelKeys(close: () => void) {
  const ref = useRef<HTMLElement>(null);
  useEffect(() => {
    const at = ref.current!;
    const opener =
      document.activeElement instanceof HTMLElement
        ? document.activeElement
        : null;
    at.focus();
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

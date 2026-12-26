import { useEffect, useRef } from "react";

// A key chord, by the letter pressed with Ctrl (or Command).
export type Shortcuts = Readonly<Record<string, () => void>>;

// Runs the action of a letter pressed with Ctrl or Command, and keeps
// the window's own meaning of the chord (a new window, closing it) from
// also running. A chord no action is bound to is left alone, as is one
// with Shift or Alt. While an element marked data-holds-shortcuts is
// shown, a bound chord does nothing at all.
export function useShortcuts(actions: Shortcuts) {
  const latest = useRef(actions);
  latest.current = actions;
  useEffect(() => {
    const press = (event: KeyboardEvent) => {
      if (!(event.ctrlKey || event.metaKey) || event.shiftKey || event.altKey)
        return;
      const action = latest.current[event.key.toLowerCase()];
      if (!action) return;
      event.preventDefault();
      if (document.querySelector("[data-holds-shortcuts]")) return;
      action();
    };
    window.addEventListener("keydown", press);
    return () => window.removeEventListener("keydown", press);
  }, []);
}

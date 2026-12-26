import { useSyncExternalStore } from "react";

const EVENTS = ["focus", "blur", "visibilitychange"] as const;

function subscribe(changed: () => void) {
  for (const name of EVENTS) addEventListener(name, changed);
  return () => {
    for (const name of EVENTS) removeEventListener(name, changed);
  };
}

const inUse = () => !document.hidden && document.hasFocus();

// Whether the person can be seeing the window: it is shown and has the
// focus.
export function useWindowInUse(): boolean {
  return useSyncExternalStore(subscribe, inUse);
}

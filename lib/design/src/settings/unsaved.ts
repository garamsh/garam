import { useEffect } from "react";

// The forms on screen holding text that was not sent yet.
const held = new Set<symbol>();

// Says a form holds such text for as long as `unsent` is true.
export function useUnsaved(unsent: boolean) {
  useEffect(() => {
    if (!unsent) return;
    const key = Symbol();
    held.add(key);
    return () => void held.delete(key);
  }, [unsent]);
}

// Whether leaving the screen would lose what was typed.
export const hasUnsaved = () => held.size > 0;

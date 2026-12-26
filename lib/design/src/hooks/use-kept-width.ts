import { useSyncExternalStore } from "react";

// Told when a width is kept in this document; the storage event reaches
// only the other ones.
const listeners = new Set<() => void>();

function subscribe(onChange: () => void): () => void {
  listeners.add(onChange);
  window.addEventListener("storage", onChange);
  return () => {
    listeners.delete(onChange);
    window.removeEventListener("storage", onChange);
  };
}

// Widths that could not be stored, kept for the visit.
const visit = new Map<string, number>();

function read(key: string): number | null {
  const held = visit.get(key);
  if (held !== undefined) return held;
  try {
    const kept = Number(window.localStorage.getItem(key));
    return kept > 0 ? kept : null;
  } catch {
    // Storage is refused: nothing is kept.
    return null;
  }
}

function keep(key: string, width: number) {
  try {
    window.localStorage.setItem(key, String(width));
    visit.delete(key);
  } catch {
    // Storage is refused or full: the width holds for this visit.
    visit.set(key, width);
  }
  listeners.forEach((told) => told());
}

/**
 * A width the person chose, remembered under `key`, and `fallback`
 * until one is chosen. The server renders the fallback.
 */
export function useKeptWidth(
  key: string,
  fallback: number,
): [number, (width: number) => void] {
  const width = useSyncExternalStore(
    subscribe,
    () => read(key) ?? fallback,
    () => fallback,
  );
  return [width, (next) => keep(key, next)];
}

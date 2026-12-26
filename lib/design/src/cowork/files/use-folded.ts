import { useState } from "react";

const FOLDED = "garam:folded-files";

const folded = (): string[] => {
  try {
    const kept: unknown = JSON.parse(localStorage.getItem(FOLDED) ?? "[]");
    if (!Array.isArray(kept)) return [];
    return kept.filter((id): id is string => typeof id === "string");
  } catch {
    return [];
  }
};

// Whether this person folded a file's preview to its line. It is theirs,
// on this device, and no part of the page (ADR-0437 decision 8).
export function useFolded(page: string) {
  const [shut, setShut] = useState(() => folded().includes(page));
  const fold = (on: boolean) => {
    setShut(on);
    const rest = folded().filter((id) => id !== page);
    try {
      localStorage.setItem(FOLDED, JSON.stringify(on ? [...rest, page] : rest));
    } catch {
      // It lasts as long as the screen does.
    }
  };
  return [shut, fold] as const;
}

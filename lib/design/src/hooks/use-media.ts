import { useCallback, useSyncExternalStore } from "react";

// Whether the window matches a media query; false where that cannot be
// asked, as on a server.
export function useMedia(query: string) {
  const watch = useCallback(
    (changed: () => void) => {
      const list = window.matchMedia?.(query);
      list?.addEventListener("change", changed);
      return () => list?.removeEventListener("change", changed);
    },
    [query],
  );
  return useSyncExternalStore(
    watch,
    () => window.matchMedia?.(query).matches ?? false,
    () => false,
  );
}

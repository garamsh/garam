import { useSyncExternalStore } from "react";

// Whom the chat on the screen is with.
let shown: string | undefined;
const watching = new Set<() => void>();

export function showingChat(with_: string | undefined) {
  shown = with_;
  for (const tell of watching) tell();
}

export function useShownChat() {
  return useSyncExternalStore(
    (changed) => {
      watching.add(changed);
      return () => watching.delete(changed);
    },
    () => shown,
  );
}

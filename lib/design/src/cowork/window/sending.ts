import { useSyncExternalStore } from "react";

// The task drafts on their way, by ID, and the comments, by what they are
// about, with the task a draft was sent as where its page was left
// before the answer came. It is held by these and not by the window or
// the page they are written in: either may close and open again
// meanwhile, and each is still sent once.
type Sending = ReadonlyMap<string, { made?: string }>;

let sending: Sending = new Map();
const watchers = new Set<() => void>();

const set = (change: (next: Map<string, { made?: string }>) => void) => {
  const next = new Map(sending);
  change(next);
  sending = next;
  for (const tell of watchers) tell();
};

const watch = (tell: () => void) => {
  watchers.add(tell);
  return () => void watchers.delete(tell);
};

export const useSending = (): Sending =>
  useSyncExternalStore(
    watch,
    () => sending,
    () => sending,
  );

// Takes a draft to send it; false where it was taken already.
export function takeToSend(id: string): boolean {
  if (sending.has(id)) return false;
  set((next) => next.set(id, {}));
  return true;
}

export const sentAs = (id: string, made: string) =>
  set((next) => next.set(id, { made }));
// It was not sent, or its line is in the body.
export const doneSending = (id: string) => set((next) => next.delete(id));

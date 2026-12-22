import { useSyncExternalStore } from "react";

import type { Refusal } from "../port/port";

// The task drafts on their way, by ID, and the comments, by what they are
// about, with the task a draft was sent as where its page was left
// before the answer came. It is held by these and not by the window or
// the page they are written in: either may close and open again
// meanwhile, and each is still sent once.
type Sending = ReadonlyMap<string, { made?: string }>;

let sending: Sending = new Map();
// Why each was not sent when it was last tried, for a window that was
// closed by then.
let refused: ReadonlyMap<string, Refusal> = new Map();
const watchers = new Set<() => void>();

const set = (
  change: (next: Map<string, { made?: string }>) => void,
  id: string,
  why?: Refusal,
) => {
  const next = new Map(sending);
  change(next);
  sending = next;
  const whys = new Map(refused);
  if (why) whys.set(id, why);
  else whys.delete(id);
  refused = whys;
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

export const useRefused = () =>
  useSyncExternalStore(
    watch,
    () => refused,
    () => refused,
  );

// Takes a draft to send it; false where it was taken already.
export function takeToSend(id: string): boolean {
  if (sending.has(id)) return false;
  set((next) => next.set(id, {}), id);
  return true;
}

export const sentAs = (id: string, made: string) =>
  set((next) => next.set(id, { made }), id);
// Its line is in the body, or it was thrown away.
export const doneSending = (id: string) => set((next) => next.delete(id), id);
export const refuseSending = (id: string, why: Refusal) =>
  set((next) => next.delete(id), id, why);

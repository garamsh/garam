import { useSyncExternalStore } from "react";

// What a bot just made was to be given and was not, by the bot, kept for
// the run until it is given.
export interface Part {
  name: string;
  give: () => Promise<unknown>;
}

const NONE: readonly Part[] = [];
const kept = new Map<string, readonly Part[]>();
const listeners = new Set<() => void>();

export const failedParts = (bot: string): readonly Part[] =>
  kept.get(bot) ?? NONE;

// Gives each part in turn, and keeps those that could not be given.
export async function giveParts(bot: string, parts: readonly Part[]) {
  const failed: Part[] = [];
  for (const part of parts) {
    try {
      await part.give();
    } catch (error) {
      console.error(error);
      failed.push(part);
    }
  }
  if (failed.length) kept.set(bot, failed);
  else kept.delete(bot);
  for (const listener of listeners) listener();
}

const listen = (listener: () => void) => {
  listeners.add(listener);
  return () => void listeners.delete(listener);
};

export const useFailedParts = (bot: string): readonly Part[] =>
  useSyncExternalStore(listen, () => failedParts(bot));

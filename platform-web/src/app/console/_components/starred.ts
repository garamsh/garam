"use client";

import { z } from "zod";

import { useStoredItem } from "@/hooks/use-stored-item";

/** A bot the visitor starred: its identifier and the name it had. */
export type StarredBot = { id: string; name: string };

const stored = z.array(z.object({ id: z.string(), name: z.string() }));

function parseStarred(raw: string | null): readonly StarredBot[] {
  if (raw === null) return [];
  try {
    return stored.parse(JSON.parse(raw));
  } catch {
    return [];
  }
}

/**
 * The bots this browser has starred in `org`, with the way to star or
 * unstar one.
 */
export function useStarred(org: string): {
  starred: readonly StarredBot[];
  toggle: (bot: StarredBot) => void;
} {
  const [raw, store] = useStoredItem(`garam-console-starred:${org}`);
  const starred = parseStarred(raw);
  function toggle(bot: StarredBot) {
    const next = starred.some((other) => other.id === bot.id)
      ? starred.filter((other) => other.id !== bot.id)
      : [...starred, bot];
    store(next.length === 0 ? null : JSON.stringify(next));
  }
  return { starred, toggle };
}

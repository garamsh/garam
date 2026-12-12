import * as Y from "yjs";

import type { Suggestion } from "./hub";

// The hub places each suggestion in the text of a checkpoint, which the
// state vector it answers with describes: which edits of each client
// that text holds. This page's text holds those and the edits made
// since, so a place is mapped through only the edits the checkpoint did
// not hold.

// The index in this text of each unit the checkpoint held and this text
// still holds. A unit the checkpoint held and an edit since removed is
// not here, and a place across one fails the match against its old text
// where it is drawn.
function checkpointUnits(text: Y.Text, vector: Map<number, number>): number[] {
  const units: number[] = [];
  let at = 0;
  for (let item = text._start; item; item = item.right) {
    if (item.deleted || !item.countable) continue;
    const held = Math.min(
      Math.max((vector.get(item.id.client) ?? 0) - item.id.clock, 0),
      item.length,
    );
    for (let i = 0; i < held; i++) units.push(at + i);
    at += item.length;
  }
  return units;
}

// The suggestions with each place mapped from the checkpoint into text.
// A place the checkpoint's units do not reach is dropped, and
// suggestions are returned whole where there is no vector to map by.
export function placedThrough(
  text: Y.Text,
  checkpoint: Uint8Array | undefined,
  suggestions: Suggestion[],
): Suggestion[] {
  if (!checkpoint) return suggestions;
  const units = checkpointUnits(text, Y.decodeStateVector(checkpoint));
  return suggestions.map((s) => {
    const at = s.place;
    if (!at || at.end > units.length) return { ...s, place: null };
    // An insertion stands just after the unit before it.
    if (at.start === at.end) {
      const start = at.start === 0 ? 0 : units[at.start - 1] + 1;
      return { ...s, place: { start, end: start } };
    }
    return {
      ...s,
      place: { start: units[at.start], end: units[at.end - 1] + 1 },
    };
  });
}

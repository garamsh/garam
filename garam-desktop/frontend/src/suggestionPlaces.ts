import * as Y from "yjs";

import type { Suggestion } from "./hub";

// The hub places each suggestion in the text of a checkpoint, and
// answers that checkpoint as a Yjs snapshot: its state vector, which
// edits of each client the text held, and its delete set, which of them
// a deletion had removed. This page's text holds those edits and the
// ones made since, so a place is mapped through only the edits the
// checkpoint did not hold.
//
// Reading the page's text this way relies on Yjs internals that its
// public API does not offer for a text held live: the linked list of
// items from `Y.Text._start`, and each item's `right`, `deleted`,
// `countable`, `length` and `id`. A Yjs upgrade can change them; the
// tests in suggestionPlaces.test.ts exercise each and fail where it
// does.

// The snapshot's delete set holds one range per run of deleted units,
// which Yjs merges where they touch, so it grows with the number of
// separate deletions in the document's history and not with its size.
// It is sent with every answer and decoded here once per answer; no
// limit is applied, and its cost is a few bytes per deleted run.
//
// Where each unit of the checkpoint's text stands in the page's text
// now: from is the index it starts at, and to the index after it. A
// unit an edit since deleted stands at one index, so from and to are
// equal there, and indexes stay aligned for every unit after it.
interface Units {
  from: number[];
  to: number[];
}

// The units of the checkpoint, or undefined where the page's text lacks
// an edit the checkpoint held (the page is behind the hub): the units
// then cannot be told apart from the hub's.
function checkpointUnits(
  text: Y.Text,
  snapshot: Uint8Array,
): Units | undefined {
  const doc = text.doc;
  if (!doc) return undefined;
  const { sv, ds } = Y.decodeSnapshot(snapshot);
  const have = Y.decodeStateVector(Y.encodeStateVector(doc));
  for (const [client, clock] of sv)
    if ((have.get(client) ?? 0) < clock) return undefined;

  const units: Units = { from: [], to: [] };
  let at = 0;
  for (let item = text._start; item; item = item.right) {
    // An item that arrived already deleted holds ContentDeleted, which
    // is not countable but still takes its units in the checkpoint's
    // text. The only other uncountable items are formatting, which this
    // plain text never holds.
    if (!item.countable && !(item.content instanceof Y.ContentDeleted))
      continue;
    const { client, clock } = item.id;
    const held = Math.min(
      Math.max((sv.get(client) ?? 0) - clock, 0),
      item.length,
    );
    for (let i = 0; i < held; i++) {
      // A unit the checkpoint had already deleted was not in its text.
      if (Y.isDeleted(ds, Y.createID(client, clock + i))) continue;
      units.from.push(at + (item.deleted ? 0 : i));
      units.to.push(at + (item.deleted ? 0 : i + 1));
    }
    if (!item.deleted) at += item.length;
  }
  return units;
}

// The suggestions with each place mapped from the checkpoint into text.
// A place the checkpoint's units do not reach, or any place where the
// page is behind the checkpoint, is dropped; suggestions are returned
// whole where there is no snapshot to map by.
//
// A span starts at its first unit and ends after its last, so an edit
// typed inside it widens it and one deleted inside it leaves text that
// no longer matches what it replaces. An insertion at the front of the
// text stays before what is typed there since the checkpoint; any other
// insertion stands just after the unit before it, so text typed at its
// place since goes after it.
export function placedThrough(
  text: Y.Text,
  snapshot: Uint8Array | undefined,
  suggestions: Suggestion[],
): Suggestion[] {
  if (!snapshot) return suggestions;
  const units = checkpointUnits(text, snapshot);
  return suggestions.map((s) => {
    const at = s.place;
    if (!units || !at || at.end > units.from.length)
      return { ...s, place: null };
    if (at.start === at.end) {
      const start = at.start === 0 ? 0 : units.to[at.start - 1];
      return { ...s, place: { start, end: start } };
    }
    return {
      ...s,
      place: { start: units.from[at.start], end: units.to[at.end - 1] },
    };
  });
}

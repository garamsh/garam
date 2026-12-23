// An organization's tint, the same on every screen that marks it
// (ADR-0398): picked from the organization's ID, so it stays where the
// name changes. Tints repeat, so a mark always carries the first letter
// too.
const TINTS = ["bg-brand/34", "bg-warn/40", "bg-info/36", "bg-ok/34"] as const;

export function orgColor(id: string): string {
  // FNV-1a, 32 bits, over the ID's UTF-8 bytes; the web computes the
  // same from the same bytes.
  let hash = 0x811c9dc5;
  for (const byte of new TextEncoder().encode(id)) {
    hash = Math.imul(hash ^ byte, 0x01000193) >>> 0;
  }
  return `${TINTS[hash % TINTS.length]} text-foreground`;
}

// What an organization's tile shows: the first letter of its name's
// first word and of its last, so "ui-review" and "ui-review-2" read
// apart; one letter for a one-word name, or for one in Hangul, two of
// which do not fit the tile.
export function orgInitial(name: string): string {
  const words = name
    .trim()
    .split(/[\s_-]+/u)
    .filter(Boolean);
  const first = (word: string | undefined) =>
    Array.from(word ?? "")[0]?.toUpperCase() ?? "";
  const letters =
    words.length > 1 && !/^\p{Script=Hangul}/u.test(words[0]!)
      ? first(words[0]) + first(words.at(-1))
      : first(words[0]);
  return letters || "?";
}

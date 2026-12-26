// An organization's tint, the same on every screen that marks it
// (ADR-0398): picked from the organization's ID, so it stays where the
// name changes. Tints repeat, so a mark always carries the first letter
// too.
const TINTS = [
  "bg-org-blue",
  "bg-org-amber",
  "bg-org-sky",
  "bg-org-green",
] as const;

export function orgColor(id: string): string {
  // FNV-1a, 32 bits, over the ID's UTF-8 bytes; the web computes the
  // same from the same bytes.
  let hash = 0x811c9dc5;
  for (const byte of new TextEncoder().encode(id)) {
    hash = Math.imul(hash ^ byte, 0x01000193) >>> 0;
  }
  return `${TINTS[hash % TINTS.length]} text-org-foreground`;
}

// The mark's letters: the first of the first and last words, one where
// the name is one word or Hangul, whose syllable fills the tile alone.
export function orgInitial(name: string): string {
  const words = name
    .trim()
    .split(/[\s_-]+/u)
    .filter(Boolean);
  const first = (word?: string) =>
    Array.from(word ?? "")[0]?.toUpperCase() ?? "";
  const letters =
    words.length > 1 && !/^\p{Script=Hangul}/u.test(words[0])
      ? first(words[0]) + first(words.at(-1))
      : first(words[0]);
  return letters || "?";
}

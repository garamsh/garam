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

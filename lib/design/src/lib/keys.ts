// How a key is written in a menu or a title. The keys are listened to
// with Ctrl or Command alike; a Mac writes them as its own symbols, in
// its own order. An app on a Mac says so once, ahead of its first screen.
let mac = false;

export function macKeys(on: boolean) {
  mac = on;
}

const SYMBOLS: Record<string, string> = {
  Alt: "⌥",
  Shift: "⇧",
  Ctrl: "⌘",
  Enter: "↩",
};
const ORDER = ["⌥", "⇧", "⌘"];

// keys is what a menu shows for a key named as "Ctrl Alt H".
export function keys(named: string): string {
  if (!mac) return named;
  const parts = named.split(" ").map((part) => SYMBOLS[part] ?? part);
  const held = ORDER.filter((mod) => parts.includes(mod));
  return [...held, ...parts.filter((part) => !ORDER.includes(part))].join("");
}

// ariaKeys is the same key as aria-keyshortcuts names it.
export function ariaKeys(named: string): string {
  return mac ? named.replace("Control", "Meta") : named;
}

import { useCallback, useState } from "react";

// Everything this app keeps in the webview's storage starts with this.
const PREFIX = "garam-desktop:";

// A value that cannot be read or parsed is read as undefined.
function load(key: string): unknown {
  try {
    return JSON.parse(localStorage.getItem(PREFIX + key) ?? "null");
  } catch {
    return undefined;
  }
}

function save(key: string, value: unknown) {
  try {
    localStorage.setItem(PREFIX + key, JSON.stringify(value));
  } catch {
    // Storage that refuses the write keeps the value for this run only.
  }
}

// moveStored moves everything kept under the owner from to the owner to,
// which is what a renamed person's sidebar and stars are kept under.
// What is already kept under to stays: the layout of another person who
// held that name is not overwritten, and the old copy is dropped.
export function moveStored(from: string, to: string) {
  const old = `${PREFIX}${from}:`;
  try {
    const keys = Array.from({ length: localStorage.length }, (_, i) =>
      localStorage.key(i),
    );
    for (const key of keys) {
      if (!key?.startsWith(old)) continue;
      const value = localStorage.getItem(key);
      localStorage.removeItem(key);
      const target = `${PREFIX}${to}:${key.slice(old.length)}`;
      if (value !== null && localStorage.getItem(target) === null)
        localStorage.setItem(target, value);
    }
  } catch {
    // Storage that refuses leaves the person's layout under the old name.
  }
}

// useStored holds a value kept under a key across runs. parse takes
// whatever was stored, so it answers for what an older build wrote.
// With no key, it reads nothing and keeps nothing past the run.
export function useStored<T>(
  key: string | undefined,
  parse: (stored: unknown) => T,
): [T, (change: (old: T) => T) => void] {
  const read = () => ({
    key,
    value: parse(key === undefined ? undefined : load(key)),
  });
  const [held, setHeld] = useState(read);
  let current = held;
  if (held.key !== key) {
    current = read();
    setHeld(current);
  }
  const change = useCallback(
    (to: (old: T) => T) =>
      setHeld((old) => {
        const value = to(old.value);
        if (old.key !== undefined) save(old.key, value);
        return { key: old.key, value };
      }),
    [],
  );
  return [current.value, change];
}

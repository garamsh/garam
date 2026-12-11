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

// useStored holds a value kept under a key across runs. parse takes
// whatever was stored, so it answers for what an older build wrote.
export function useStored<T>(
  key: string,
  parse: (stored: unknown) => T,
): [T, (change: (old: T) => T) => void] {
  const read = () => ({ key, value: parse(load(key)) });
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
        save(old.key, value);
        return { key: old.key, value };
      }),
    [],
  );
  return [current.value, change];
}

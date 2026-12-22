import { useSyncExternalStore } from "react";

// The messages being or already sent again. A conversation is drawn
// anew each time it is opened, so what it has sent again is kept here,
// by core: else its button would take a second press until the new
// message is read.
type Resent = { keys: ReadonlySet<string>; listeners: Set<() => void> };

const all = new WeakMap<object, Resent>();

function of(core: object): Resent {
  let found = all.get(core);
  if (!found) {
    found = { keys: new Set(), listeners: new Set() };
    all.set(core, found);
  }
  return found;
}

export function useResent(core: object, other: string) {
  const resent = of(core);
  const keys = useSyncExternalStore(
    (listener) => {
      resent.listeners.add(listener);
      return () => resent.listeners.delete(listener);
    },
    () => resent.keys,
  );
  const prefix = `${other}\n`;
  const change = (id: string, sent: boolean) => {
    const next = new Set(resent.keys);
    if (sent) next.add(prefix + id);
    else next.delete(prefix + id);
    resent.keys = next;
    for (const listener of resent.listeners) listener();
  };
  return {
    // The ids of this conversation's messages sent again.
    ids: new Set(
      [...keys]
        .filter((key) => key.startsWith(prefix))
        .map((key) => key.slice(prefix.length)),
    ),
    // Takes the message for sending again; false where it is taken.
    take: (id: string) => {
      if (resent.keys.has(prefix + id)) return false;
      change(id, true);
      return true;
    },
    // Gives back one that could not be sent.
    release: (id: string) => change(id, false),
  };
}

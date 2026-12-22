import { useEffect, useState } from "react";

import { useEnv } from "../env/env";
import type { ReplyStore } from "../port/port";

// What was being written in a window that closed, by who wrote it and
// what it was about. An empty one was sent or emptied here, so what the
// store held of it before is not read again.
const unsent = new Map<string, string>();
// Moves each time everything is forgotten.
let forgotten = 0;

// Who writes, and in which organization, as what they write is kept by:
// another account signed in on the same window finds none of it.
// Undefined while the app does not know who it is.
export function useWriter(): string | undefined {
  const { signedIn } = useEnv();
  return signedIn && `${signedIn.person} ${signedIn.org}`;
}

// Drops all that is held of what was not sent. The app calls it as the
// person signs out, and empties its own store with it.
export function forgetUnsent() {
  forgotten++;
  unsent.clear();
}

// The text of a box in a small window: closed and opened again, the
// window holds what was being written in it. `about` names what the box
// is for, so each has its own. With a store it outlives the app too.
// While nobody knows who writes, the text is this box's alone: it is
// kept nowhere, and nothing kept is shown.
export function useUnsent(
  about: string,
  store?: ReplyStore,
): [string, (text: string) => void] {
  const [, redraw] = useState(0);
  const [loose, setLoose] = useState("");
  const writer = useWriter();
  const key = writer && `${writer} ${about}`;
  useEffect(() => {
    if (!key) return;
    let current = true;
    const since = forgotten;
    const held =
      store && !unsent.has(key) && !loose
        ? store.readReply(key)
        : Promise.resolve(loose);
    void held.then((text) => {
      if (!current) return;
      if (text && !unsent.has(key) && since === forgotten) {
        unsent.set(key, text);
        redraw((n) => n + 1);
      }
      setLoose("");
    });
    return () => {
      current = false;
    };
  }, [key, store, loose]);
  return [
    key ? (unsent.get(key) ?? "") : loose,
    (text) => {
      if (!key) return setLoose(text);
      unsent.set(key, text);
      if (text) void store?.keepReply(key, text);
      else void store?.dropReply(key);
      redraw((n) => n + 1);
    },
  ];
}

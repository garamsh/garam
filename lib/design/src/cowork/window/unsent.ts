import { useEffect, useState } from "react";

import { useEnv } from "../env/env";
import type { ReplyStore } from "../port/port";

// What was being written in a window that closed, by who wrote it and
// what it was about. An empty one was sent or emptied here, so what the
// store held of it before is not shown again.
const unsent = new Map<string, string>();
// Those whose store was asked for what it holds.
const asked = new Set<string>();
// Those the store could not keep as they are now.
const unkept = new Set<string>();
// Those whose store could not say what it holds.
const unread = new Set<string>();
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
  asked.clear();
  unkept.clear();
  unread.clear();
}

// Two texts written about one thing: neither is dropped for the other.
const both = (one: string, other: string) =>
  one && other && one !== other ? `${one}\n${other}` : one || other;

async function put(key: string, text: string, store?: ReplyStore) {
  unsent.set(key, text);
  const since = forgotten;
  // What the store holds is read before it is written over.
  if (store && unread.has(key)) {
    await bring(key, store);
    if (since !== forgotten) return;
    if (unread.has(key)) return void unkept.add(key);
    text = unsent.get(key) ?? "";
  }
  try {
    await (text ? store?.keepReply(key, text) : store?.dropReply(key));
    unkept.delete(key);
  } catch {
    if (since === forgotten) unkept.add(key);
  }
}

// Brings in what the store holds, once, beside what was written here
// before it answered.
async function bring(key: string, store: ReplyStore) {
  if (asked.has(key)) return;
  asked.add(key);
  unread.delete(key);
  const since = forgotten;
  try {
    const kept = await store.readReply(key);
    if (since !== forgotten || !kept) return;
    const now = unsent.get(key);
    if (now === undefined) unsent.set(key, kept);
    else if (now) await put(key, both(kept, now), store);
  } catch {
    // It is asked again as something is written, or by the next window.
    if (since !== forgotten) return;
    asked.delete(key);
    unread.add(key);
  }
}

// Whether something is being changed in a window, which finds it again
// as it opens. What it said before is the `initial` of its box.
export function useChange(about: string) {
  const key = `${useWriter()} ${about}`;
  const [changing, setChanging] = useState(() => unsent.has(key));
  return {
    changing,
    begin: () => setChanging(true),
    // The change was kept, or given up.
    end: () => {
      unsent.delete(key);
      setChanging(false);
    },
  };
}

// The text of a box in a small window: closed and opened again, the
// window holds what was being written in it. `about` names what the box
// is for, so each has its own. With a store it outlives the app too.
// While nobody knows who writes, the text is this box's alone: it is
// kept nowhere, and nothing kept is shown.
export function useUnsent(
  about: string,
  store?: ReplyStore,
  // What the box says before anything is written in it.
  initial = "",
): {
  text: string;
  setText: (text: string) => void;
  // Empties the box of what was sent, unless it was written on since,
  // by this box or by one opened after it.
  sent: (text: string) => void;
  // Whether the store failed to keep it.
  unkept: boolean;
  // Whether what it holds from before could not be read.
  unread: boolean;
} {
  const [, redraw] = useState(0);
  const [loose, setLoose] = useState<string>();
  const writer = useWriter();
  const key = writer && `${writer} ${about}`;
  useEffect(() => {
    if (!key) return;
    let current = true;
    void (async () => {
      const read = store && bring(key, store);
      // What was written before it was known by whom is theirs.
      const wrote = loose
        ? put(key, both(unsent.get(key) ?? "", loose), store)
        : undefined;
      if (loose !== undefined) setLoose(undefined);
      await read;
      await wrote;
      if (current) redraw((n) => n + 1);
    })();
    return () => {
      current = false;
    };
  }, [key, store, loose]);
  return {
    text: (key && unsent.get(key)) ?? loose ?? initial,
    setText: (text) => {
      if (!key) return setLoose(text);
      void put(key, text, store).then(() => redraw((n) => n + 1));
      redraw((n) => n + 1);
    },
    sent: (text) => {
      if (!key) return setLoose((now) => (now === text ? undefined : now));
      if (unsent.get(key) === text)
        void put(key, "", store).then(() => redraw((n) => n + 1));
      redraw((n) => n + 1);
    },
    unkept: !!key && unkept.has(key),
    unread: !!key && unread.has(key),
  };
}

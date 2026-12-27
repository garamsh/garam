import {
  type Dispatch,
  type SetStateAction,
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
} from "react";

import { heldNow, holdAgain, HELD } from "./use-held";

// What a window shows, given to the window that takes its place: where
// the person is, and what they typed and did not send. It goes from
// memory to memory, never to disk and to no log.

// What each part of the page gives, by its name.
const live = new Map<string, () => unknown>();
// What was given to this page and no part has taken yet.
let given = new Map<string, unknown>();
// The parts whose work no other window can go on with.
const busy = new Set<object>();

// The page's parts as they are now, by name.
export type Snapshot = ReadonlyMap<string, unknown>;

// Has `read` say what another window is given under `name`, until the
// answer is called. The latest of a name counts.
export function onHand(name: string, read: () => unknown): () => void {
  live.set(name, read);
  return () => {
    if (live.get(name) === read) live.delete(name);
  };
}

// What was given to this page under `name`, once.
export function takeHanded<T>(name: string): T | undefined {
  const found = given.get(name) as T | undefined;
  given.delete(name);
  return found;
}

// What puts a value into each part of the page, by its name.
const takers = new Map<string, (value: unknown) => void>();
const listeners = new Set<(name: string, value: unknown) => void>();

// Puts `value` into the part named `name`, as from outside the page:
// now where the part is up, else as it next comes up. A value put so is
// told to no listener.
export function putHanded(name: string, value: unknown) {
  const take = takers.get(name);
  if (take) take(value);
  else given.set(name, value);
}

// Tells `listener` each value a part takes on from the page itself,
// until the answer is called.
export function onHandedChange(
  listener: (name: string, value: unknown) => void,
): () => void {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}

// Drops what no part has taken: the person who wrote it signed out.
export const forgetHanded = () => given.clear();

const NONE = Symbol("nothing given");

// useState whose value goes along to the window that takes this one's
// place. `name` is the page's alone, and with what the value is about.
export function useHanded<T>(
  name: string,
  initial: T | (() => T),
): [T, Dispatch<SetStateAction<T>>];
export function useHanded<T = undefined>(
  name: string,
): [T | undefined, Dispatch<SetStateAction<T | undefined>>];
export function useHanded<T>(
  name: string,
  initial?: T | (() => T),
): [T, Dispatch<SetStateAction<T>>] {
  const [value, set] = useState<T>(() => {
    const found = given.has(name) ? given.get(name) : NONE;
    if (found !== NONE) return found as T;
    return typeof initial === "function"
      ? (initial as () => T)()
      : (initial as T);
  });
  const now = useRef(value);
  // The value listeners were last told of, or need not be told.
  const told = useRef(value);
  useLayoutEffect(() => {
    now.current = value;
    if (Object.is(told.current, value)) return;
    told.current = value;
    for (const listener of listeners) listener(name, value);
  });
  useLayoutEffect(() => {
    // A screen that is opened anew later begins as ever.
    given.delete(name);
    const take = (put: unknown) => {
      told.current = put as T;
      now.current = put as T;
      set(() => put as T);
    };
    takers.set(name, take);
    const off = onHand(name, () => now.current);
    return () => {
      if (takers.get(name) === take) takers.delete(name);
      off();
    };
  }, [name]);
  return [value, set];
}

// Says from now on whether `one` is on its way here, as an upload is,
// which no other window can finish.
export function fillHands(one: object, is: boolean) {
  if (is) busy.add(one);
  else busy.delete(one);
}

// Says while `is` that something is on its way here that no other window
// can finish, such as a sign-in or a key being typed.
export function useBusyHands(is: boolean) {
  useEffect(() => {
    if (!is) return;
    const one = {};
    fillHands(one, true);
    return () => fillHands(one, false);
  }, [is]);
}

const OPEN =
  '[role="dialog"][data-state="open"], [role="alertdialog"][data-state="open"]';

// Whether the page has something in hand that has to end before another
// window can take its place. A dialog is the person's to close.
export const handsFull = () =>
  busy.size > 0 ||
  document.querySelector(OPEN) !== null ||
  [...heldNow().values.values()].some(acting);

// An act on its way (useHeldAct): only this window learns how it ends.
const acting = (value: unknown) =>
  typeof value === "object" &&
  value !== null &&
  (value as { busy?: unknown }).busy === true;

export function snapshot(): Snapshot {
  const all = new Map<string, unknown>(given);
  for (const [name, read] of live) all.set(name, read());
  const held = heldNow();
  all.set(HELD, {
    values: new Map([...held.values].filter(([, value]) => !acting(value))),
    scrolls: held.scrolls,
  });
  return all;
}

// Has the page open on `shot`. It is called before the page is drawn.
export function restore(shot: Snapshot) {
  given = new Map(shot);
  const held = takeHanded<ReturnType<typeof heldNow>>(HELD);
  if (held?.values instanceof Map && held.scrolls instanceof Map)
    holdAgain(held);
}

const TAG = "~";

// Marks a value that cannot go along.
class Unpackable extends Error {}

async function packed(value: unknown): Promise<unknown> {
  const each = (all: unknown[]) => Promise.all(all.map(packed));
  switch (typeof value) {
    case "undefined":
      return { [TAG]: "none" };
    case "function":
    case "symbol":
    case "bigint":
      throw new Unpackable();
    case "object":
      break;
    default:
      return value;
  }
  if (value === null) return null;
  if (Array.isArray(value)) return each(value);
  if (value instanceof Set) return { [TAG]: "set", of: await each([...value]) };
  if (value instanceof Map)
    return { [TAG]: "map", of: await each([...value].map((one) => [...one])) };
  if (value instanceof Date) return { [TAG]: "date", at: value.getTime() };
  if (value instanceof File)
    return {
      [TAG]: "file",
      name: value.name,
      type: value.type,
      modified: value.lastModified,
      data: await base64(value),
    };
  const proto = Object.getPrototypeOf(value);
  if (proto !== Object.prototype && proto !== null) throw new Unpackable();
  const names = Object.keys(value);
  const fields = await each(Object.values(value));
  const all = Object.fromEntries(names.map((name, i) => [name, fields[i]]));
  return names.includes(TAG) ? { [TAG]: "object", of: all } : all;
}

const base64 = (file: File) =>
  new Promise<string>((done, failed) => {
    const reader = new FileReader();
    reader.onload = () => done(String(reader.result).replace(/^[^,]*,/, ""));
    reader.onerror = () => failed(new Unpackable());
    reader.readAsDataURL(file);
  });

function unpacked(value: unknown): unknown {
  if (typeof value !== "object" || value === null) return value;
  if (Array.isArray(value)) return value.map(unpacked);
  const one = value as Record<string, unknown>;
  const fields = (of: object) =>
    Object.fromEntries(
      Object.entries(of).map(([name, field]) => [name, unpacked(field)]),
    );
  switch (one[TAG]) {
    case undefined:
      return fields(one);
    case "none":
      return undefined;
    case "set":
      return new Set((one.of as unknown[]).map(unpacked));
    case "map":
      return new Map(
        (one.of as [unknown, unknown][]).map(
          ([key, held]) => [unpacked(key), unpacked(held)] as const,
        ),
      );
    case "date":
      return new Date(one.at as number);
    case "file":
      return new File(
        [Uint8Array.from(atob(one.data as string), (c) => c.charCodeAt(0))],
        one.name as string,
        { type: one.type as string, lastModified: one.modified as number },
      );
    case "object":
      return fields(one.of as object);
  }
  throw new Unpackable();
}

// A snapshot as text. What cannot go along is left out.
export async function pack(shot: Snapshot): Promise<string> {
  const parts = await Promise.all(
    [...shot].map(async ([name, value]) => {
      try {
        return [[name, await packed(value)]];
      } catch (error) {
        if (!(error instanceof Unpackable)) throw error;
        // Its name alone: the value is the person's.
        console.error("a part of the page does not go along", part(name));
        return [];
      }
    }),
  );
  return JSON.stringify(parts.flat());
}

const part = (name: string) => name.split(" ")[0];

// What `pack` wrote, by this version of the app or another: a part that
// cannot be read is left out.
export function unpack(text: string): Snapshot {
  const shot = new Map<string, unknown>();
  let parts: unknown;
  try {
    parts = JSON.parse(text);
  } catch {
    return shot;
  }
  if (!Array.isArray(parts)) return shot;
  for (const one of parts) {
    if (!Array.isArray(one) || typeof one[0] !== "string") continue;
    try {
      shot.set(one[0], unpacked(one[1]));
    } catch {
      console.error("a part of the page before is not read", part(one[0]));
    }
  }
  return shot;
}

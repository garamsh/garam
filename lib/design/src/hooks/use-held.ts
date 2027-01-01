import {
  createContext,
  createElement,
  type ReactNode,
  useCallback,
  useContext,
  useLayoutEffect,
  useRef,
  useState,
  useSyncExternalStore,
} from "react";

// Where a person was on a screen they left: what they had chosen, what
// they were writing and how far they had scrolled. A screen is taken
// down with the menu that showed it, and finds these again as it comes
// back. They are held in memory alone, never on disk and in no log.

// What one held thing is about: the organization ("" where there is
// none), the screen, and what on it, such as the ID of a page.
export interface HeldAbout {
  org: string;
  screen: string;
  id?: string;
}

const values = new Map<string, unknown>();
const scrolls = new Map<string, number>();
// What was held before the account was read, by the name it went to, so
// that what was started under the old name still reaches it.
const moved = new Map<string, string>();

const listeners = new Set<() => void>();
const changed = () => {
  for (const listener of listeners) listener();
};
const subscribe = (listener: () => void) => {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
};

// Whose the held things are: an account, or one not read yet.
type Owner = string | { unread: number };

const Account = createContext<Owner | undefined>(undefined);

let unreads = 0;

const named = (owner: Owner, rest: string) =>
  `${JSON.stringify(owner)}\n${rest}`;

// Puts what was held before the account was read under the account.
function move(from: Owner, to: Owner) {
  const prefix = named(from, "");
  for (const map of [values, scrolls] as Map<string, unknown>[])
    for (const [name, held] of [...map])
      if (name.startsWith(prefix)) {
        const next = named(to, name.slice(prefix.length));
        map.delete(name);
        map.set(next, held);
        moved.set(name, next);
      }
  changed();
}

// Says whose the screens under it are, so another account finds nothing
// of it. `account` is undefined while it is not read: what is held
// meanwhile goes to the account first read, and to no later one. A
// screen outside one holds its state only while it is up.
export function HeldFor({
  account,
  children,
}: {
  account: string | undefined;
  children: ReactNode;
}) {
  const [unread] = useState(() => ({ unread: ++unreads }));
  const [known, setKnown] = useState(account !== undefined);
  if (account !== undefined && !known) setKnown(true);
  const moving = useRef(account === undefined);
  useLayoutEffect(() => {
    if (account === undefined || !moving.current) return;
    moving.current = false;
    move(unread, account);
  }, [account, unread]);
  const owner = account ?? (known ? undefined : unread);
  return createElement(Account.Provider, { value: owner }, children);
}

// The name everything held goes to another window under (use-handed.ts).
export const HELD = "held";

// Everything held, and what puts it back in a page that is not drawn yet.
export const heldNow = () => ({ values, scrolls });
export function holdAgain(held: {
  values: ReadonlyMap<string, unknown>;
  scrolls: ReadonlyMap<string, number>;
}) {
  for (const [name, value] of held.values) values.set(name, value);
  for (const [name, at] of held.scrolls) scrolls.set(name, at);
  changed();
}

// Drops everything held. An app calls it as the person signs out.
export function forgetHeld() {
  values.clear();
  scrolls.clear();
  moved.clear();
  changed();
}

const thing = ({ org, screen, id }: HeldAbout) =>
  JSON.stringify([org, screen, id ?? ""]);

function useName(about: HeldAbout): string | undefined {
  const owner = useContext(Account);
  return owner === undefined ? undefined : named(owner, thing(about));
}

const NOTHING = Symbol("nothing held");

const UNHELD: HeldAbout = { org: "", screen: "" };

// State that outlives the screen, and that every screen showing the same
// thing follows. `drop` empties it, as sending or throwing away what was
// written does.
export function useHeld<T>(
  about: HeldAbout,
  initial: T,
): [T, (next: T | ((was: T) => T)) => void, () => void] {
  const name = useName(about);
  const [own] = useState(() => new Map<string, unknown>());
  const store = name === undefined ? own : values;
  const key = name ?? thing(about);
  const read = () => (store.has(key) ? store.get(key) : NOTHING);
  const held = useSyncExternalStore(subscribe, read, read);
  const set = useCallback(
    (next: T | ((was: T) => T)) => {
      const at = moved.get(key) ?? key;
      const was = store.has(at) ? (store.get(at) as T) : initial;
      store.set(
        at,
        typeof next === "function" ? (next as (was: T) => T)(was) : next,
      );
      changed();
    },
    [store, key, initial],
  );
  const drop = useCallback(() => {
    store.delete(moved.get(key) ?? key);
    changed();
  }, [store, key]);
  return [held === NOTHING ? initial : (held as T), set, drop];
}

// Where an act on what is held stands.
export interface HeldActing {
  busy?: boolean;
  failure?: string;
}

const IDLE: HeldActing = {};

// What a screen last read, which it draws as it comes back while it reads
// again. A read that fails is not held: the account may have lost what it
// showed. A screen not told what to hold under holds nothing.
export function useHeldRead<T>(
  about: HeldAbout | undefined,
): [T | undefined, (read: T) => void, () => void] {
  const [kept, keep, drop] = useHeld<T | undefined>(about ?? UNHELD, undefined);
  const held = about !== undefined;
  const hold = useCallback(
    (read: T) => {
      if (held) keep(read);
    },
    [keep, held],
  );
  return [about ? kept : undefined, hold, drop];
}

// An act on its way, which a screen that is left and come back to still
// shows as on its way, so it is not sent twice. `send` says when it is
// done and does what follows; `failed` words why it was not.
export function useHeldAct(about: HeldAbout): [
  HeldActing,
  (send: () => Promise<unknown>, failed: (error: unknown) => string) => void,
  // Forgets a failure that no longer stands.
  () => void,
] {
  const [acting, setActing, drop] = useHeld<HeldActing>(about, IDLE);
  const act = useCallback(
    (send: () => Promise<unknown>, failed: (error: unknown) => string) => {
      setActing({ busy: true });
      send().then(drop, (error: unknown) =>
        setActing({ failure: failed(error) }),
      );
    },
    [setActing, drop],
  );
  return [acting, act, drop];
}

// How long a box is waited on to grow back to where it was left.
const WAIT = 3000;

// What the person does to a box that says they are moving it themselves.
const TAKEN = ["wheel", "pointerdown", "touchstart", "keydown"] as const;

// What each scrolling box shows, apart from whose it is.
const shows = new WeakMap<HTMLElement, string>();

// A ref for a box that scrolls: it is put back where it was left, once
// what it holds has grown that far, unless the person moves it first.
export function useHeldScroll(about: HeldAbout) {
  const name = useName(about);
  return useCallback(
    (box: HTMLElement | null) => {
      if (!box || name === undefined) return;
      // A box that goes on showing the same thing, as when the account
      // is read, stays where it is.
      const shown = name.slice(name.indexOf("\n") + 1);
      const stays = shows.get(box) === shown && box.scrollTop > 0;
      shows.set(box, shown);
      if (stays) scrolls.set(name, box.scrollTop);
      let wanted = stays ? 0 : (scrolls.get(name) ?? 0);
      const grown = new MutationObserver(() => put());
      let late: ReturnType<typeof setTimeout> | undefined;
      const taken = () => {
        wanted = 0;
        grown.disconnect();
        clearTimeout(late);
      };
      const put = () => {
        if (!wanted) return;
        box.scrollTop = wanted;
        if (box.scrollTop >= wanted - 1) taken();
      };
      // While it is on its way back, where it stands is not where the
      // person left it.
      const left = () => {
        if (!wanted) scrolls.set(name, box.scrollTop);
      };
      // A box another screen used keeps none of that screen's scroll.
      if (!stays && !wanted && box.scrollTop) box.scrollTop = 0;
      box.addEventListener("scroll", left);
      for (const event of TAKEN)
        box.addEventListener(event, taken, { passive: true });
      put();
      if (wanted) {
        grown.observe(box, { childList: true, subtree: true });
        // What has not grown that far by then is not waited for.
        late = setTimeout(taken, WAIT);
      }
      return () => {
        clearTimeout(late);
        grown.disconnect();
        box.removeEventListener("scroll", left);
        for (const event of TAKEN) box.removeEventListener(event, taken);
      };
    },
    [name],
  );
}

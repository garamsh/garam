import {
  createContext,
  createElement,
  type ReactNode,
  useCallback,
  useContext,
  useState,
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

const Account = createContext<string | undefined>(undefined);

// Says whose the screens under it are, so another account finds nothing
// of it. A screen outside one, or under one that does not know whose it
// is, holds its state only while it is up.
export function HeldFor({
  account,
  children,
}: {
  account: string | undefined;
  children: ReactNode;
}) {
  return createElement(Account.Provider, { value: account }, children);
}

// Drops everything held. An app calls it as the person signs out.
export function forgetHeld() {
  values.clear();
  scrolls.clear();
}

function useName({ org, screen, id }: HeldAbout): string | undefined {
  const account = useContext(Account);
  return account === undefined
    ? undefined
    : JSON.stringify([account, org, screen, id ?? ""]);
}

// State that outlives the screen. `drop` empties it, as sending or
// throwing away what was written does.
export function useHeld<T>(
  about: HeldAbout,
  initial: T,
): [T, (next: T | ((was: T) => T)) => void, () => void] {
  const name = useName(about);
  const [own] = useState(() => new Map<string, unknown>());
  const [, draw] = useState(0);
  const store = name === undefined ? own : values;
  const key = name ?? "";
  const value = store.has(key) ? (store.get(key) as T) : initial;
  const set = useCallback(
    (next: T | ((was: T) => T)) => {
      const was = store.has(key) ? (store.get(key) as T) : initial;
      store.set(
        key,
        typeof next === "function" ? (next as (was: T) => T)(was) : next,
      );
      draw((n) => n + 1);
    },
    [store, key, initial],
  );
  const drop = useCallback(() => {
    store.delete(key);
    draw((n) => n + 1);
  }, [store, key]);
  return [value, set, drop];
}

// What the person does to a box that says they are moving it themselves.
const TAKEN = ["wheel", "pointerdown", "touchstart", "keydown"] as const;

// A ref for a box that scrolls: it is put back where it was left, once
// what it holds has grown that far, unless the person moves it first.
export function useHeldScroll(about: HeldAbout) {
  const name = useName(about);
  return useCallback(
    (box: HTMLElement | null) => {
      if (!box || name === undefined) return;
      let wanted = scrolls.get(name) ?? 0;
      const grown = new MutationObserver(() => put());
      const taken = () => {
        wanted = 0;
        grown.disconnect();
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
      if (!wanted && box.scrollTop) box.scrollTop = 0;
      box.addEventListener("scroll", left);
      for (const event of TAKEN)
        box.addEventListener(event, taken, { passive: true });
      put();
      if (wanted) grown.observe(box, { childList: true, subtree: true });
      return () => {
        grown.disconnect();
        box.removeEventListener("scroll", left);
        for (const event of TAKEN) box.removeEventListener(event, taken);
      };
    },
    [name],
  );
}

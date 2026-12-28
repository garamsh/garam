import {
  useCallback,
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
} from "react";

import {
  onHandedChange,
  putHanded,
  snapshot,
} from "@garam/design/hooks/use-handed";
import { heldNow, holdAgain } from "@garam/design/hooks/use-held";

// The one history of the screens the window has shown, which Back and
// Forward walk: Alt with Left or Right, and the side buttons of a
// mouse. A screen is what says which content it shows: a tab, a view,
// what is open, the detail beside it, a section of Settings. No screen
// keeps a history of its own: it is read from the values the screens
// already keep (useHanded and useHeld), and from those a screen offers
// with useReturnable. Filters, searches, dialogs, menus and forms are
// not of it.

// A value a screen keeps in its own state, which Back and Forward put
// back.
interface Returnable {
  value: unknown;
  set: (value: never) => void;
}

const offered = new Map<string, Returnable>();
const offers = new Set<() => void>();

// Has Back and Forward read `value` under `name`, and set it again.
export function useReturnable<T>(
  name: string,
  value: T,
  set: (value: T) => void,
) {
  const kept = useRef<Returnable>({ value, set });
  useLayoutEffect(() => {
    const changed = !Object.is(kept.current.value, value);
    kept.current.value = value;
    kept.current.set = set;
    if (changed) for (const told of offers) told();
  });
  useLayoutEffect(() => {
    const mine = kept.current;
    offered.set(name, mine);
    return () => {
      if (offered.get(name) === mine) offered.delete(name);
    };
  }, [name]);
}

// The values that say what each screen shows, by the screen.
const HANDED: Record<string, string[]> = {
  chat: ["chat.open", "chat.panel"],
  inbox: ["inbox.box", "inbox.tab", "inbox.selected", "app.reviewing"],
  settings: ["app.section"],
  bots: ["app.bot"],
  teams: ["app.teams"],
};
// Those named for what they are about, by how their names begin.
const HANDED_ABOUT: Record<string, string> = { teams: "team.tab " };
const OFFERED: Record<string, string[]> = {
  cowork: ["cowork.place", "cowork.view", "cowork.history"],
  documents: ["cowork.place", "cowork.view", "cowork.history"],
  settings: ["settings.skill", "automations.open"],
  bots: ["automations.open"],
};

// Whether the screen `view` keeps what it shows under this held name.
function heldOf(
  view: string,
  screen: string,
  id: string,
  bot: unknown,
): boolean {
  switch (view) {
    case "store":
      if (screen === "store") return id === "open";
      if (screen === "products") return id === "open" || id === "part";
      // An order's own ID; with a slash it is a draft.
      return screen === "orders" && !id.includes("/");
    case "teams":
      return id === "open" && ["teams", "bots", "people"].includes(screen);
    case "bots":
    case "chat":
      return screen === "botPage" && id === bot;
    case "skills":
      return screen === "skills";
  }
  return false;
}

export interface Place {
  handed: Map<string, unknown>;
  held: Map<string, unknown>;
  offered: Map<string, unknown>;
  // How far the boxes of the screen were scrolled as it was left.
  scrolls?: Map<string, number>;
  boxes?: [Element, number][];
}

const idOf = (value: unknown) =>
  typeof value === "object" && value !== null
    ? (value as { id?: unknown }).id
    : value;

// A participant read again is the same one.
const same = (name: string, a: unknown, b: unknown) =>
  name === "chat.open"
    ? idOf(a) === idOf(b)
    : Object.is(a, b) || JSON.stringify(a) === JSON.stringify(b);

// The screen the window shows now; none before there is one, and none
// of those that only make something.
function read(): Place | undefined {
  const all = snapshot();
  const view = all.get("app.view") as string | undefined;
  if (view === undefined || view === "new" || view === "first") return;
  const names = ["app.view", "app.org", ...(HANDED[view] ?? [])];
  const about = HANDED_ABOUT[view];
  if (about)
    names.push(...[...all.keys()].filter((name) => name.startsWith(about)));
  const handed = new Map(
    names.filter((name) => all.has(name)).map((name) => [name, all.get(name)]),
  );
  const org = all.get("app.org");
  const bot = view === "chat" ? idOf(all.get("chat.open")) : all.get("app.bot");
  const held = new Map<string, unknown>();
  for (const [key, value] of heldNow().values) {
    const [of, screen, id] = JSON.parse(
      key.slice(key.indexOf("\n") + 1),
    ) as string[];
    if ((of === "" || of === org) && heldOf(view, screen, id, bot))
      held.set(key, value);
  }
  const own = new Map<string, unknown>();
  for (const name of OFFERED[view] ?? []) {
    const one = offered.get(name);
    if (one) own.set(name, one.value);
  }
  return { handed, held, offered: own };
}

// Whether `b` shows something else than `a`. A part that only one of
// them had up says nothing, and a held one not yet set is its first.
function differs(a: Place, b: Place): boolean {
  for (const map of ["handed", "offered"] as const)
    for (const [name, value] of b[map])
      if (a[map].has(name) && !same(name, a[map].get(name), value)) return true;
  const keys = new Set([...a.held.keys(), ...b.held.keys()]);
  return [...keys].some((key) => !same(key, a.held.get(key), b.held.get(key)));
}

// How long a screen gone back to is waited on to be as it was, how
// often one value of it is put again, and how long after a person's
// touch a change is theirs.
const SETTLE = 1500;
const TRIES = 5;
const THEIRS = 5000;

// What is open over the page, which Back leaves to the person.
const OVER = ["dialog", "alertdialog", "menu"]
  .map((role) => `[role="${role}"][data-state="open"]`)
  .join(", ");

// Keeps the history of the window's screens. `leave` runs a move once
// what is unsent may be left, `going` is told of the screen about to be
// gone to, and `paused` holds the history still. It starts over for
// another `account`; one not read yet is no other one. `buttons` tells of the side buttons of a mouse
// where the page is told no press of them. The answer says that what
// comes next is a move, made by something other than a touch on the
// page.
export function usePlaces({
  account,
  paused,
  leave,
  going,
  buttons,
}: {
  account: string | undefined;
  paused: boolean;
  leave: (act: () => void) => void;
  going: (view: string) => void;
  buttons: (walk: (by: -1 | 1) => void) => () => void;
}): () => void {
  const now = useRef({ paused, leave, going });
  useLayoutEffect(() => {
    now.current = { paused, leave, going };
  });
  // The last account read, and how often another has taken its place.
  const [known, setKnown] = useState({ account, others: 0 });
  if (account !== undefined && account !== known.account)
    setKnown({
      account,
      others: known.others + (known.account === undefined ? 0 : 1),
    });
  const touched = useRef(0);
  const moved = useCallback(() => {
    touched.current = Date.now();
  }, []);
  useEffect(() => {
    const places: Place[] = [];
    let at = 0;
    let waiting: ReturnType<typeof setTimeout> | undefined;
    let settling: (() => void) | undefined;
    const boxes = new Set<Element>();

    const note = () => {
      waiting = undefined;
      if (settling || now.current.paused) return;
      const place = read();
      if (!place) return;
      const last = places[at];
      if (!last) places[0] = place;
      else if (!differs(last, place)) {
        places[at] = { ...place, scrolls: last.scrolls, boxes: last.boxes };
      } else if (Date.now() - touched.current < THEIRS) {
        places.splice(++at, places.length, place);
        touched.current = 0;
      } else places[at] = place;
    };
    const soon = () => {
      waiting ??= setTimeout(note, 0);
    };

    // Keeps how far the screen was scrolled, before a touch moves it.
    const keep = () => {
      if (waiting !== undefined) {
        clearTimeout(waiting);
        note();
      }
      const last = places[at];
      if (!last) return;
      last.scrolls = new Map(heldNow().scrolls);
      for (const box of boxes) if (!box.isConnected) boxes.delete(box);
      last.boxes = [...boxes].map((box) => [box, box.scrollTop]);
    };

    const show = (place: Place) => {
      const tries = new Map<string, number>();
      const again = (name: string) => {
        const n = tries.get(name) ?? 0;
        tries.set(name, n + 1);
        return n < TRIES;
      };
      const { scrolls } = heldNow();
      for (const [name, top] of place.scrolls ?? []) scrolls.set(name, top);
      const put = () => {
        const all = snapshot();
        for (const [name, value] of place.handed)
          if (
            (!all.has(name) || !same(name, all.get(name), value)) &&
            again(name)
          )
            putHanded(name, value);
        const { values } = heldNow();
        const shown = read();
        const gone = [...(shown?.held.keys() ?? [])].filter(
          (key) => !place.held.has(key),
        );
        const wanted = [...place.held].filter(
          ([key, value]) => !same(key, values.get(key), value),
        );
        if (gone.length || wanted.length) {
          for (const key of gone) if (again(key)) values.delete(key);
          holdAgain({
            values: new Map(wanted.filter(([key]) => again(key))),
            scrolls: new Map(),
          });
        }
        for (const [name, value] of place.offered) {
          const one = offered.get(name);
          if (one && !same(name, one.value, value) && again(name))
            one.set(value as never);
        }
        for (const [box, top] of place.boxes ?? [])
          if (box.isConnected && box.scrollTop !== top && again("box"))
            box.scrollTop = top;
      };
      const every = setInterval(put, 50);
      const end = setTimeout(() => settling?.(), SETTLE);
      settling = () => {
        settling = undefined;
        clearInterval(every);
        clearTimeout(end);
        const shown = read();
        if (shown)
          places[at] = {
            ...shown,
            scrolls: place.scrolls,
            boxes: place.boxes,
          };
      };
      put();
    };

    const walk = (by: -1 | 1) => {
      if (now.current.paused || document.querySelector(OVER)) return;
      settling?.();
      const here = read();
      // From a screen that is of no history, Back shows the last that
      // is.
      let to = here ? at + by : by < 0 ? at : -1;
      while (here && places[to] && !differs(places[to], here)) to += by;
      const place = places[to];
      if (!place) return;
      now.current.leave(() => {
        at = to;
        touched.current = 0;
        now.current.going(place.handed.get("app.view") as string);
        show(place);
      });
    };

    const touch = () => {
      keep();
      settling?.();
      touched.current = Date.now();
    };
    const key = (event: KeyboardEvent) => {
      const by =
        event.key === "ArrowLeft"
          ? -1
          : event.key === "ArrowRight"
            ? 1
            : undefined;
      if (!by || !event.altKey) return;
      if (event.ctrlKey || event.metaKey || event.shiftKey) return;
      if (event.defaultPrevented) return;
      // Where Alt and an arrow move by a word, they stay the field's.
      if (
        navigator.platform.startsWith("Mac") &&
        (event.target as Element).closest?.(
          "input, textarea, [contenteditable]",
        )
      )
        return;
      event.preventDefault();
      walk(by);
    };
    const touches = (event: Event) => {
      if (event instanceof KeyboardEvent) {
        // Alt going down to walk the history moves nothing.
        if (event.altKey) return keep();
        // Typing narrows what is shown and is no move; Enter may open.
        const field = (event.target as Element).closest?.(
          "input, textarea, [contenteditable]",
        );
        if (field && event.key !== "Enter") {
          keep();
          settling?.();
          touched.current = 0;
          return;
        }
      } else if ((event as MouseEvent).button > 2) return keep();
      touch();
    };
    const side = (event: MouseEvent) => {
      if (event.button !== 3 && event.button !== 4) return;
      // The webview has a history of its own, which is not this one.
      event.preventDefault();
      if (event.type === "mouseup") walk(event.button === 3 ? -1 : 1);
    };
    const scrolled = (event: Event) => {
      if (event.target instanceof Element) boxes.add(event.target);
    };

    const changes = new MutationObserver(soon);
    changes.observe(document.body, {
      subtree: true,
      childList: true,
      attributes: true,
      characterData: true,
    });
    const off = onHandedChange(soon);
    offers.add(soon);
    document.addEventListener("pointerdown", touches, true);
    document.addEventListener("keydown", touches, true);
    document.addEventListener("scroll", scrolled, true);
    window.addEventListener("keydown", key);
    window.addEventListener("mousedown", side);
    window.addEventListener("mouseup", side);
    const unheard = buttons((by) => {
      // As a press on the page does, it keeps the screen as it is left.
      keep();
      walk(by);
    });
    soon();
    return () => {
      unheard();
      settling?.();
      clearTimeout(waiting);
      changes.disconnect();
      off();
      offers.delete(soon);
      document.removeEventListener("pointerdown", touches, true);
      document.removeEventListener("keydown", touches, true);
      document.removeEventListener("scroll", scrolled, true);
      window.removeEventListener("keydown", key);
      window.removeEventListener("mousedown", side);
      window.removeEventListener("mouseup", side);
    };
  }, [known.others, buttons]);
  return moved;
}

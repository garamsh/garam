import {
  createContext,
  type ReactNode,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useRef,
  useState,
} from "react";

import { escapeHtml } from "./caret";
import { composing } from "./composing";
import type { Lang, T } from "./i18n";
import {
  block,
  type Block,
  childrenOf,
  emptyPage,
  type Kind,
  kindFromName,
  ME,
  newId,
  type Page,
  type PropDef,
  type State,
  type Grant,
  type InboxItem,
  type Role,
  type Template,
  type Value,
  type Room,
  type Version,
  type ViewType,
} from "./model";
import { sample } from "./seed";
import { applyStep, changedPages, type Step } from "./undo";

const KEY = "garam-cowork-proto-state-v5";

function load(t: T, lang: Lang): State {
  try {
    const stored = localStorage.getItem(KEY);
    if (stored) {
      const read = JSON.parse(stored) as State;
      return {
        ...read,
        versions: Object.fromEntries(
          Object.entries(read.versions ?? {}).map(([k, list]) => [
            k,
            list.map((v) => ({ ...v, authors: v.authors ?? [v.by] })),
          ]),
        ),
        orgDefault: read.orgDefault ?? "edit",
        chats: read.chats ?? {},
        rooms: read.rooms ?? {},
        inbox: read.inbox ?? [],
      };
    }
  } catch {
    localStorage.removeItem(KEY);
  }
  return sample(t, lang);
}

// The sheet a page's properties are defined in: its parent's, or the
// top's.
const sheetOwner = (s: State, owner: string | null): PropDef[] =>
  owner ? s.pages[owner].sheet : s.rootSheet;

const setSheet = (s: State, owner: string | null, sheet: PropDef[]) => {
  if (owner) s.pages[owner].sheet = sheet;
  else s.rootSheet = sheet;
};

// A change marks the page with who made it and keeps its state in the
// page's history: a new version when a minute has passed or someone
// else writes, otherwise the latest version follows the change.
// An automatic version closes after this long or this many changed
// lines, whichever comes first (ADR-0363 decision 10).
const VERSION_GAP_MS = 5 * 60_000;
const VERSION_LINES = 50;

let versionsOf: (p: Page) => Version[] = () => [];

// The work each writer is doing now, which every version it changes
// records; a bot sets it for the length of a task.
const causeOf: Record<string, string | undefined> = {};

const changedLines = (a: Block[], b: Block[]) => {
  const before = new Map(a.map((x) => [x.id, x.text]));
  let n = Math.abs(a.length - b.length);
  for (const x of b) if (before.has(x.id) && before.get(x.id) !== x.text) n++;
  return n;
};

const touch = (p: Page, by: string) => {
  p.at = Date.now();
  p.by = by;
  const list = versionsOf(p);
  const last = list.at(-1);
  const cause = causeOf[by];
  const now: Version = {
    at: p.at,
    by,
    authors: [by],
    cause,
    title: p.title,
    blocks: structuredClone(p.blocks),
    values: structuredClone(p.values),
  };
  const before = list.at(-2);
  const open =
    last &&
    !last.tag &&
    last.cause === cause &&
    p.at - last.at < VERSION_GAP_MS &&
    changedLines(before?.blocks ?? [], p.blocks) < VERSION_LINES;
  if (open)
    list[list.length - 1] = {
      ...now,
      at: last.at,
      authors: [by, ...last.authors.filter((a) => a !== by)],
    };
  else list.push(now);
  if (list.length > 40) list.splice(0, list.length - 40);
};

// Every change the screens make. Each takes who makes it, so a bot's
// edit is told apart from the person's.
function actions(
  update: (fn: (s: State) => void, merge?: string, by?: string) => void,
  get: () => State,
) {
  // Every change runs on a copy of the state; its versions are that
  // copy's.
  const edit = (fn: (s: State) => void, merge?: string, by = ME) =>
    update(
      (s) => {
        versionsOf = (p) => (s.versions[p.id] ??= []);
        fn(s);
      },
      merge,
      by,
    );
  return {
    peek: get,
    createPage(
      parent: string | null,
      fields: Partial<
        Pick<Page, "title" | "values" | "view" | "collection" | "blocks">
      > = {},
      by = ME,
    ): string {
      const siblings = childrenOf(get(), parent);
      const made = {
        ...emptyPage(parent, (siblings.at(-1)?.order ?? -1) + 1, by),
        ...fields,
      };
      made.valueBy = Object.fromEntries(
        Object.keys(made.values).map((k) => [k, by]),
      );
      edit(
        (s) => {
          s.pages[made.id] = made;
          if (parent) s.pages[parent].collection = true;
        },
        undefined,
        by,
      );
      return made.id;
    },
    setTitle(id: string, title: string, by = ME) {
      edit(
        (s) => {
          s.pages[id].title = title;
          touch(s.pages[id], by);
        },
        `title:${id}`,
        by,
      );
    },
    setBlocks(id: string, blocks: Block[], by = ME) {
      edit(
        (s) => {
          s.pages[id].blocks = blocks;
          touch(s.pages[id], by);
        },
        `blocks:${id}:${blocks.length}`,
        by,
      );
    },
    // A block placed after another, or in its place where that one is
    // an empty line.
    insertBlock(id: string, after: string, made: Block, replaceEmpty: boolean) {
      edit(
        (s) => {
          const p = s.pages[id];
          const at = p.blocks.findIndex((b) => b.id === after);
          const empty = replaceEmpty && at >= 0 && p.blocks[at].text === "";
          p.blocks.splice(
            at < 0 ? p.blocks.length : at + (empty ? 0 : 1),
            empty ? 1 : 0,
            made,
          );
          touch(p, made.by);
        },
        undefined,
        made.by,
      );
    },
    patchBlock(id: string, blockId: string, patch: Partial<Block>, by = ME) {
      edit(
        (s) => {
          const p = s.pages[id];
          p.blocks = p.blocks.map((b) =>
            b.id === blockId ? { ...b, ...patch, by } : b,
          );
          touch(p, by);
        },
        by === ME ? `block:${blockId}` : `bot:${id}`,
        by,
      );
    },
    setValue(id: string, prop: string, value: Value, by = ME) {
      edit(
        (s) => {
          const p = s.pages[id];
          if (value === null || value === "") delete p.values[prop];
          else p.values[prop] = value;
          p.valueBy[prop] = by;
          touch(p, by);
        },
        undefined,
        by,
      );
    },
    // A property named and nothing else: its kind is guessed from the
    // name and can be changed afterwards.
    addProp(owner: string | null, name: string, kind?: Kind): PropDef {
      const def: PropDef = {
        id: newId("prop"),
        name,
        kind: kind ?? kindFromName(name),
      };
      if (def.kind === "select") def.options = [];
      edit((s) => setSheet(s, owner, [...sheetOwner(s, owner), def]));
      return def;
    },
    renameProp(owner: string | null, prop: string, name: string) {
      edit((s) =>
        setSheet(
          s,
          owner,
          sheetOwner(s, owner).map((d) => (d.id === prop ? { ...d, name } : d)),
        ),
      );
    },
    removeProp(owner: string | null, prop: string) {
      edit((s) => {
        setSheet(
          s,
          owner,
          sheetOwner(s, owner).filter((d) => d.id !== prop),
        );
        for (const p of Object.values(s.pages))
          if (p.parent === owner) delete p.values[prop];
      });
    },
    moveProp(owner: string | null, prop: string, to: number) {
      edit((s) => {
        const sheet = [...sheetOwner(s, owner)];
        const from = sheet.findIndex((d) => d.id === prop);
        if (from < 0) return;
        const [moved] = sheet.splice(from, 1);
        sheet.splice(from < to ? to - 1 : to, 0, moved);
        setSheet(s, owner, sheet);
      });
    },
    addOption(owner: string | null, prop: string, name: string): string {
      const id = newId("opt");
      edit((s) =>
        setSheet(
          s,
          owner,
          sheetOwner(s, owner).map((d) =>
            d.id === prop
              ? { ...d, options: [...(d.options ?? []), { id, name }] }
              : d,
          ),
        ),
      );
      return id;
    },
    setView(id: string, view: ViewType) {
      edit((s) => {
        const p = s.pages[id];
        p.view = view;
        p.collection = true;
      });
    },
    setGroup(id: string, prop: string) {
      edit((s) => {
        s.pages[id].group = prop;
        s.pages[id].columns = undefined;
      });
    },
    setDateProp(id: string, prop: string) {
      edit((s) => {
        s.pages[id].dateProp = prop;
      });
    },
    setColumns(id: string, columns: string[]) {
      edit((s) => {
        s.pages[id].columns = columns;
      });
    },
    // Moves a page under a parent, before a sibling or at the end.
    movePage(id: string, parent: string | null, before: string | null) {
      edit((s) => {
        const moving = s.pages[id];
        const siblings = childrenOf(s, parent).filter((p) => p.id !== id);
        const at = before
          ? siblings.findIndex((p) => p.id === before)
          : siblings.length;
        siblings.splice(at < 0 ? siblings.length : at, 0, moving);
        siblings.forEach((p, i) => (s.pages[p.id].order = i));
        if (moving.parent !== parent) {
          moving.values = {};
          moving.valueBy = {};
        }
        moving.parent = parent;
        if (parent) s.pages[parent].collection = true;
      });
    },
    trash(id: string) {
      edit((s) => {
        s.pages[id].trashed = true;
      });
    },
    restore(id: string) {
      edit((s) => {
        s.pages[id].trashed = false;
      });
    },
    duplicate(id: string): string {
      const from = get().pages[id];
      const copy: Page = {
        ...structuredClone(from),
        id: newId("p"),
        order: from.order + 0.5,
        at: Date.now(),
        by: ME,
      };
      copy.blocks = copy.blocks.map((b) => ({ ...b, id: newId("b") }));
      edit((s) => {
        s.pages[copy.id] = copy;
        childrenOf(s, from.parent).forEach((p, i) => (s.pages[p.id].order = i));
      });
      return copy.id;
    },
    // A page made from a template: its blocks, its children's sheet and
    // view, and the children it starts with, each with fresh IDs.
    applyTemplate(id: string, template: Template) {
      const ids = new Map<string, string>();
      const remap = (old: string) => {
        if (!ids.has(old)) ids.set(old, newId("prop"));
        return ids.get(old)!;
      };
      const sheet = template.page.sheet.map((d) => ({
        ...d,
        id: remap(d.id),
      }));
      edit((s) => {
        const p = s.pages[id];
        p.blocks = template.page.blocks.map((b) => ({
          ...b,
          id: newId("b"),
          by: ME,
        }));
        p.sheet = sheet;
        p.view = template.page.view;
        p.collection = template.page.collection;
        p.group = template.page.group && remap(template.page.group);
        p.dateProp = template.page.dateProp && remap(template.page.dateProp);
        if (!p.title) {
          const name = template.name;
          p.title = typeof name === "string" ? name : "";
        }
        template.children.forEach((c, i) => {
          const child = emptyPage(id, i);
          child.title = c.title;
          child.values = Object.fromEntries(
            Object.entries(c.values).map(([k, v]) => [remap(k), v]),
          );
          child.valueBy = Object.fromEntries(
            Object.keys(child.values).map((k) => [k, ME]),
          );
          s.pages[child.id] = child;
        });
        touch(p, ME);
      });
    },
    // Grants of this page's own, or none to take its parent's again.
    setShare(id: string, grants: Grant[] | undefined, restricted = false) {
      edit((s) => {
        s.pages[id].share = grants;
        s.pages[id].restricted = grants ? restricted : undefined;
      });
    },
    setPublicLink(id: string, on: boolean) {
      edit((s) => {
        s.pages[id].publicLink = on;
      });
    },
    // The organization's role on one page and those under it; the
    // organization's default is left alone.
    setOrgRole(id: string, role: Role) {
      edit((s) => {
        s.pages[id].orgRole = role;
      });
    },
    setOrgDefault(role: Role) {
      edit((s) => {
        s.orgDefault = role;
      });
    },
    say(pageId: string, who: string, text: string) {
      edit((s) => {
        (s.chats[pageId] ??= []).push({
          id: newId("msg"),
          who,
          text,
          at: Date.now(),
        });
      });
    },
    makeRoom(title: string): string {
      const id = newId("room");
      edit((s) => {
        s.rooms[id] = { id, title, members: [ME], at: Date.now() };
      });
      return id;
    },
    setRoom(id: string, change: Partial<Pick<Room, "title" | "members">>) {
      edit((s) => {
        Object.assign(s.rooms[id], change);
      });
    },
    dismiss(itemId: string) {
      edit((s) => {
        s.inbox = s.inbox.filter((i) => i.id !== itemId);
      });
    },
    restoreInbox(item: InboxItem) {
      edit((s) => {
        s.inbox = [item, ...s.inbox.filter((i) => i.id !== item.id)].sort(
          (a, b) => b.at - a.at,
        );
      });
    },
    // An item of the Inbox made a page at the top, its words the
    // title and who sent it the first line; the item leaves the Inbox
    // and the conversation of the new page starts with it.
    inboxToPage(itemId: string, intro: string): string {
      const id = newId("page");
      edit((s) => {
        const item = s.inbox.find((i) => i.id === itemId);
        if (!item) return;
        const siblings = childrenOf(s, null);
        const made = {
          ...emptyPage(null, (siblings.at(-1)?.order ?? -1) + 1, ME),
          id,
          title: item.text,
        };
        made.blocks = [block("p", escapeHtml(intro), ME)];
        s.pages[id] = made;
        s.chats[id] = [
          { id: newId("msg"), who: item.from, text: item.text, at: item.at },
        ];
        s.inbox = s.inbox.filter((i) => i.id !== itemId);
      });
      return id;
    },
    // Bringing a version back is one more change, kept as a version
    // of its own, so it can be undone the same way.
    restoreVersion(id: string, version: Version) {
      causeOf[ME] = "restore";
      edit((s) => {
        const p = s.pages[id];
        p.title = version.title;
        p.blocks = structuredClone(version.blocks);
        p.values = structuredClone(version.values);
        touch(p, ME);
      });
      causeOf[ME] = undefined;
    },
    // A page and every page under it as they stood at a moment.
    restoreTree(id: string, at: number) {
      causeOf[ME] = "restore";
      edit((s) => {
        const walk = (pageId: string) => {
          const p = s.pages[pageId];
          const then = (s.versions[pageId] ?? [])
            .filter((v) => v.at <= at)
            .at(-1);
          if (then) {
            p.title = then.title;
            p.blocks = structuredClone(then.blocks);
            p.values = structuredClone(then.values);
            touch(p, ME);
          }
          for (const c of childrenOf(s, pageId)) walk(c.id);
        };
        walk(id);
      });
      causeOf[ME] = undefined;
    },
    // Takes back what one person or bot changed since a version and
    // leaves everyone else's changes standing.
    revertAuthor(id: string, who: string, since: Version) {
      causeOf[ME] = "restore";
      edit((s) => {
        const p = s.pages[id];
        const then = new Map(since.blocks.map((b) => [b.id, b]));
        p.blocks = p.blocks
          .filter((b) => b.by !== who || then.has(b.id))
          .map((b) => (b.by === who ? structuredClone(then.get(b.id)!) : b));
        for (const [prop, by] of Object.entries(p.valueBy))
          if (by === who) {
            const old = since.values[prop];
            if (old === undefined) delete p.values[prop];
            else p.values[prop] = structuredClone(old);
          }
        touch(p, ME);
      });
      causeOf[ME] = undefined;
    },
    // Names the page as it stands now.
    tagVersion(id: string, who: string, tag: string, task?: "start" | "end") {
      edit((s) => {
        const p = s.pages[id];
        (s.versions[id] ??= []).push({
          at: Date.now(),
          by: who,
          authors: [who],
          cause: causeOf[who],
          tag,
          task,
          title: p.title,
          blocks: structuredClone(p.blocks),
          values: structuredClone(p.values),
        });
      });
    },
    setCause(who: string, cause: string | undefined) {
      causeOf[who] = cause;
    },
    // A bot's word to the person, one per page: a second word about
    // the same page replaces the first instead of piling up.
    notify(from: string, text: string, page: string) {
      edit((s) => {
        s.inbox = [
          { id: newId("in"), from, text, at: Date.now(), page },
          ...s.inbox.filter((i) => !(i.from === from && i.page === page)),
        ];
      });
    },
    saveTemplate(id: string) {
      const s = get();
      const p = s.pages[id];
      const template: Template = {
        id: newId("tpl"),
        name: p.title || "—",
        page: {
          blocks: structuredClone(p.blocks),
          sheet: structuredClone(p.sheet),
          view: p.view,
          collection: p.collection,
          group: p.group,
          dateProp: p.dateProp,
        },
        children: childrenOf(s, id).map((c) => ({
          title: c.title,
          values: structuredClone(c.values),
        })),
      };
      edit((st) => {
        st.templates = [...st.templates, template];
      });
    },
  };
}

export type Actions = ReturnType<typeof actions>;

// Where the latest change stands: kept in this browser, on its way,
// refused by storage, or kept here while the connection is gone.
export type SaveState = "saved" | "saving" | "failed" | "offline";

interface Store {
  state: State;
  act: Actions;
  // Starts over with the sample and returns what it replaced, which
  // `restore` puts back.
  reset: () => State;
  restore: (before: State) => void;
  // Takes back the viewer's own latest change to a page, and puts it
  // back: never a bot's, never another page's.
  undo: (pageId: string) => boolean;
  redo: (pageId: string) => boolean;
  save: SaveState;
  retrySave: () => void;
}

const StoreContext = createContext<Store | null>(null);

// The part of a change Ctrl+Z may take back. Making a page is not:
// Ctrl+Z on a page reaches its words, title and properties, and a page
// leaves only by the trash, which says so and offers Undo. The parent
// turning into a collection for its new child stays with the child.
function undoable(pages: Step["pages"]): Step["pages"] {
  const made = Object.values(pages).filter((c) => !c.before && c.after);
  if (!made.length) return pages;
  const out: Step["pages"] = {};
  for (const [id, change] of Object.entries(pages)) {
    if (!change.before) continue;
    const before = { ...change.before };
    if (change.after) before.collection = change.after.collection;
    if (JSON.stringify(before) !== JSON.stringify(change.after))
      out[id] = { before, after: change.after };
  }
  return out;
}

// Typing in one line within this long is one step to undo.
const MERGE_MS = 1200;

export function StoreProvider({
  t,
  lang,
  children,
}: {
  t: T;
  lang: Lang;
  children: ReactNode;
}) {
  const [state, setState] = useState(() => load(t, lang));
  const latest = useRef(state);
  latest.current = state;

  const past = useRef<Step[]>([]);
  const future = useRef<Step[]>([]);

  // Changes are applied to a copy of the latest state, so several in
  // one event build on each other. Each change to pages is a step,
  // except that typing in one place is one step.
  const update = useCallback(
    (fn: (s: State) => void, merge?: string, by = ME) => {
      const before = latest.current;
      const next = structuredClone(before);
      fn(next);
      const pages = undoable(changedPages(before, next));
      if (Object.keys(pages).length) {
        const now = Date.now();
        const last = past.current.at(-1);
        if (
          merge &&
          last?.merge === merge &&
          last.by === by &&
          now - last.at < MERGE_MS
        ) {
          for (const [id, change] of Object.entries(pages))
            last.pages[id] = {
              before: id in last.pages ? last.pages[id].before : change.before,
              after: change.after,
            };
          last.at = now;
        } else {
          past.current.push({ by, merge, at: now, pages });
          if (past.current.length > 300) past.current.shift();
        }
        if (by === ME) future.current = [];
      }
      latest.current = next;
      setState(next);
    },
    [],
  );
  const step = useCallback(
    (from: Step[], to: Step[], pageId: string, back: boolean) => {
      // A step whose lines others have all changed since takes
      // nothing back; it is passed over, so one key press always shows
      // a change.
      for (let i = from.length - 1; i >= 0; i--) {
        const s = from[i];
        if (s.by !== ME || !(pageId in s.pages)) continue;
        from.splice(i, 1);
        s.merge = undefined;
        to.push(s);
        const next = applyStep(latest.current, s, back);
        if (JSON.stringify(next.pages) === JSON.stringify(latest.current.pages))
          continue;
        latest.current = next;
        setState(next);
        return true;
      }
      return false;
    },
    [],
  );
  const undo = useCallback(
    (pageId: string) => step(past.current, future.current, pageId, true),
    [step],
  );
  const redo = useCallback(
    (pageId: string) => step(future.current, past.current, pageId, false),
    [step],
  );
  const act = useMemo(() => actions(update, () => latest.current), [update]);

  const [save, setSave] = useState<SaveState>("saved");
  const [attempt, setAttempt] = useState(0);
  const first = useRef(true);
  useEffect(() => {
    if (first.current) {
      first.current = false;
      return;
    }
    // The save itself never waits; the word that reports it does, while
    // a character is being composed (composing.ts).
    const show = (next: SaveState) =>
      composing.after(setSave, () => setSave(next));
    show(navigator.onLine ? "saving" : "offline");
    const timer = setTimeout(() => {
      try {
        localStorage.setItem(KEY, JSON.stringify(state));
        show(navigator.onLine ? "saved" : "offline");
      } catch {
        show("failed");
      }
    }, 250);
    return () => clearTimeout(timer);
  }, [state, attempt]);
  useEffect(() => {
    const follow = () =>
      setSave((now) =>
        now === "failed" ? now : navigator.onLine ? "saved" : "offline",
      );
    addEventListener("online", follow);
    addEventListener("offline", follow);
    return () => {
      removeEventListener("online", follow);
      removeEventListener("offline", follow);
    };
  }, []);
  const retrySave = useCallback(() => setAttempt((n) => n + 1), []);

  const reset = useCallback(() => {
    const before = latest.current;
    const fresh = sample(t, lang);
    past.current = [];
    future.current = [];
    latest.current = fresh;
    setState(fresh);
    location.hash = "";
    return before;
  }, [t, lang]);
  const restore = useCallback((before: State) => {
    latest.current = before;
    setState(before);
  }, []);

  const value = useMemo(
    () => ({ state, act, reset, restore, undo, redo, save, retrySave }),
    [state, act, reset, restore, undo, redo, save, retrySave],
  );
  return (
    <StoreContext.Provider value={value}>{children}</StoreContext.Provider>
  );
}

export function useStore() {
  const store = useContext(StoreContext);
  if (!store) throw new Error("useStore outside StoreProvider");
  return store;
}

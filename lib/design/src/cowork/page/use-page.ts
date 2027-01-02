import { useCallback, useEffect, useRef, useState, useMemo } from "react";

import type { Block, Grant, Page, Role } from "../port/model";
import {
  codeOf,
  type CoworkPort,
  type Keeping,
  type KeptWriting,
  type LivePage,
  NO_CHANGE,
  type PageCursor,
  refusalOf,
} from "../port/port";
import { composing } from "../editor/composing";
import { canEdit } from "../tree/tree";
import { type Draft, draftOf, putBack } from "./draft";
import type { SaveState } from "./header";
import {
  type Change,
  type Conflict,
  type Rebased,
  rebase,
  sameLines,
} from "./rebase";
import {
  SAVE_PAUSE,
  SAVE_TOGETHER,
  SAVE_WITHIN,
  SAVING_AFTER,
  typing,
} from "./save-rhythm";

export type { Change } from "./rebase";

// Where the person's change meets another writer's, until they say which
// to keep.
interface Found {
  // The change, and the page it was made over.
  base: Page;
  change: Change;
  rebased: Rebased;
  // The page on the screen meanwhile, and what was written on it since.
  shown: Page;
  typed: Change | null;
}

// One opening of one page: what the person has written and not yet had
// kept belongs to it, so a write that is still out when they go to
// another page ends up on the page it was for and on no other.
interface Session {
  id: string;
  // The page as the port last said it, which `out` and then `pending`
  // are changes to.
  base: Page | null;
  latest: Page | null;
  pending: Change | null;
  // The change the port has been asked to keep and has not answered.
  out: Change | null;
  // A later state of the page that came while a write was out.
  arrived: Page | null;
  // The port told of a state while something written here was not kept,
  // so the page is read again once it is.
  missed: boolean;
  failed: SaveState | null;
  found: Found | null;
  // The writing that goes on now, and the try to write again.
  running: Promise<void> | null;
  trying: Promise<void> | null;
  // Typing waits for the pause `quiet`, and for `cap` since `since` at
  // the longest; while `hurry` what is written next goes at once.
  quiet?: ReturnType<typeof setTimeout>;
  cap?: ReturnType<typeof setTimeout>;
  since?: number;
  hurry: boolean;
  // Someone else has their caret in the page.
  together: boolean;
  // Where the person asked to go, until what they wrote is kept, they
  // write on or they say to stay.
  leaving: { go: () => void } | null;
  // Nothing more of this opening is written or shown: a later one took
  // over what it could not keep, the page was lost or the port dropped.
  taken: boolean;
  // The port refused it because the page is not the person's to reach.
  gone: boolean;
  // A write of the app's own is out (`afterSaves`), with what follows it
  // still to be written.
  held: boolean;
  // Writes what this opening holds, or tries again to.
  keep?: () => Promise<void>;
  // Opens the page afresh, where this opening is the one on the screen.
  reopen?: () => void;
  // The record that holds what is unsaved here, what became of it, the
  // write of it that goes on and the one that is due.
  record: string | null;
  kept: Keeping | null;
  noting: Promise<void>;
  // A confirmed refusal deleted the record, and none is written until
  // the server answers for the page again.
  dropped: boolean;
  due?: ReturnType<typeof setTimeout>;
  // The records kept from before that are still to be put back, and
  // those whose writing has no place on the page.
  queue: KeptWriting[];
  unplaced: Unplaced[];
  restoring: boolean;
  // Puts the next of the queue back, once all else is saved.
  next?: () => Promise<void>;
  // Says on the screen what of the above changed.
  tell?: () => void;
}

// Writing kept from before that could not be put back: its record and
// what of it is to be shown.
interface Unplaced {
  record: string;
  title?: string;
  lines?: string[];
}

const opened = (id: string): Session => ({
  id,
  base: null,
  latest: null,
  pending: null,
  out: null,
  arrived: null,
  missed: false,
  failed: null,
  found: null,
  running: null,
  trying: null,
  hurry: false,
  together: false,
  leaving: null,
  taken: false,
  gone: false,
  held: false,
  record: null,
  kept: null,
  noting: Promise.resolve(),
  dropped: false,
  queue: [],
  unplaced: [],
  restoring: false,
});

// Whether a refusal says the page is not there for the person, so that
// no later try will keep what was written on it.
const unreachable = (error: unknown) =>
  [403, 404].includes((error as { status?: number } | null)?.status ?? 0);

const applied = (page: Page, change: Change): Page => ({
  ...page,
  ...(change.title !== undefined && { title: change.title }),
  ...(change.blocks && { blocks: change.blocks }),
});
// The page `fresh` with its title as it was `typed`, where a server that
// keeps none of the spaces around it answers the same words: drawn over
// what is being typed, its title would take the last space and the caret.
const asTyped = (fresh: Page, ...typed: (string | undefined)[]): Page => {
  const title = typed.find((t) => t?.trim() === fresh.title);
  return title === undefined ? fresh : { ...fresh, title };
};
const nothing = (change: Change) =>
  change.title === undefined && change.blocks === undefined;
const between = (from: Page, to: Page): Change => ({
  ...(from.title !== to.title && { title: to.title }),
  ...(!sameLines(from.blocks, to.blocks) && { blocks: to.blocks }),
});

// The page `fresh` with a conflict decided one way, and with what was
// written while it was open.
function decided(found: Found, fresh: Page, keep: "mine" | "theirs"): Page {
  const kept = applied(fresh, found.rebased.take(keep));
  return found.typed
    ? applied(kept, rebase(found.shown, found.typed, kept).take("mine"))
    : kept;
}

// What a session holds that the server does not, and the page it is a
// change to.
type Unkept = { base: Page; change: Change };
function unkept(s: Session): Unkept | null {
  if (!s.base) return null;
  if (s.found)
    return {
      base: s.found.base,
      change: between(s.found.base, decided(s.found, s.base, "mine")),
    };
  const change = { ...s.out, ...s.pending };
  return nothing(change) ? null : { base: s.base, change };
}

// Whether something of it is still to reach the server: an edit not kept,
// or a write of the app's own with what follows it.
const owes = (s: Session) => s.held || !!unkept(s);

// A link to a page is compared and put back without the title it shows.
const untitled = () => "";

// A change is in its record within a second of being made.
const NOTE_WITHIN = 500;

// Writes the record of what is unsaved in a session, or deletes it once
// the server holds all of it (ADR-0440 decision 4).
function note(port: CoworkPort, s: Session): Promise<void> {
  clearTimeout(s.due);
  s.due = undefined;
  const drafts = port.drafts;
  if (!drafts) return s.noting;
  s.noting = s.noting
    .then(async () => {
      const was = unkept(s);
      const draft =
        was &&
        (await draftOf(
          was.base,
          applied(was.base, was.change),
          s.found ? null : s.out,
          untitled,
        ));
      if (s.taken) return;
      // What a confirmed refusal deleted is not kept again until the
      // server has answered for the page.
      if (draft && s.dropped) {
        s.kept = "off";
      } else if (draft) {
        s.record ??= crypto.randomUUID();
        s.kept = await drafts.keep({
          id: s.record,
          page: s.id,
          version: was.base.version,
          draft,
        });
      } else {
        if (s.record) await drafts.drop(s.record);
        s.record = null;
        s.kept = null;
      }
      s.tell?.();
    })
    .catch(() => {
      s.kept = "off";
      s.tell?.();
    });
  return s.noting;
}

const noteSoon = (port: CoworkPort, s: Session) => {
  s.due ??= setTimeout(() => void note(port, s), NOTE_WITHIN);
};

// Tells the store whether the page is the person's to write. A store
// that cannot be told keeps what it has.
const access = async (port: CoworkPort, page: string, writes: boolean) => {
  await port.drafts?.access(page, writes).catch(() => undefined);
};

const drop = (port: CoworkPort, record: string | null | undefined) => {
  if (record) void port.drafts?.drop(record).catch(() => undefined);
};

// A page with writing on it was refused. Where the store deleted what it
// held for that, the screen says it is not kept.
const refused = (port: CoworkPort, s: Session) => {
  s.noting = s.noting
    .then(async () => {
      if ((await port.drafts?.access(s.id, false)) !== true) return;
      s.dropped = true;
      s.record = null;
      s.kept = unkept(s) ? "off" : null;
      s.tell?.();
    })
    .catch(() => undefined);
};

// All that a record holds, where none of it can be put back.
const whole = (draft: Draft) => ({
  ...(draft.title && { title: draft.title.text }),
  ...(draft.runs.length && { lines: draft.runs.flatMap((r) => r.lines) }),
});

// The openings that ended with an edit the port would not keep, by the
// page: the next opening of that page takes the edit over.
const left = new WeakMap<CoworkPort, Map<string, Session>>();
const leftOn = (port: CoworkPort) => {
  let pages = left.get(port);
  if (!pages) left.set(port, (pages = new Map()));
  return pages;
};
const park = (port: CoworkPort, s: Session) => {
  const pages = leftOn(port);
  if (owes(s) && !s.taken) pages.set(s.id, s);
  else if (pages.get(s.id) === s) pages.delete(s.id);
};
const takeOver = (port: CoworkPort, next: Session): Unkept | null => {
  const s = leftOn(port).get(next.id);
  // One still writing is left to finish: taken over, what it has yet to
  // write would be dropped.
  if (!s || s.held) return null;
  s.taken = true;
  leftOn(port).delete(next.id);
  next.record = s.record;
  next.kept = s.kept;
  return unkept(s);
};

// The openings on the screen now.
const onScreen = new WeakMap<CoworkPort, Set<Session>>();
const screensOf = (port: CoworkPort) => {
  let sessions = onScreen.get(port);
  if (!sessions) onScreen.set(port, (sessions = new Set()));
  return sessions;
};

// A write of the app's own was not made, since what the person wrote on
// the page is not kept yet.
export class NotSaved extends Error {}

// Writing that can no longer be kept, of a page the person may no longer
// reach or that is gone, for the app to show so it can be copied.
export interface Stranded {
  id: string;
  title: string;
  blocks: Block[];
  // The record that keeps it on this computer.
  record?: string;
}

// What was unwritten on a page as it was taken from the screen.
const lost = new WeakMap<CoworkPort, Map<string, Stranded>>();
const lostOn = (port: CoworkPort) => {
  let pages = lost.get(port);
  if (!pages) lost.set(port, (pages = new Map()));
  return pages;
};
const strand = (s: Session): Stranded | null => {
  const was = unkept(s);
  if (!was) return null;
  const { title, blocks } = applied(was.base, was.change);
  return { id: s.id, title, blocks, ...(s.record && { record: s.record }) };
};
const sessionsOf = (port: CoworkPort) => [
  ...screensOf(port),
  ...leftOn(port).values(),
];

export function stranded(port: CoworkPort): Stranded[] {
  const out = new Map(lostOn(port));
  for (const s of sessionsOf(port)) {
    const found = s.gone && strand(s);
    if (found) out.set(found.id, found);
  }
  return [...out.values()];
}

// The page `id` is no longer the person's to read: what a screen left
// behind of it is stranded, and is written nowhere. A host calls it
// where it turns the person away from a page without opening it.
export function lose(port: CoworkPort, id: string) {
  const s = leftOn(port).get(id);
  if (!s) return;
  const was = strand(s);
  if (was) lostOn(port).set(id, was);
  forsake(s);
  leftOn(port).delete(id);
}

// Nothing of the session waits for a pause any more.
const settled = (s: Session) => {
  clearTimeout(s.quiet);
  clearTimeout(s.cap);
  s.quiet = s.cap = s.since = undefined;
};

// Ends an opening: nothing of it is written or counted as unwritten.
const forsake = (s: Session) => {
  settled(s);
  s.taken = true;
  s.held = false;
  s.base = s.latest = null;
  s.pending = s.out = s.found = null;
};

// The person gives up what is stranded of the page `id`. A screen that
// still has that page open reads it again.
export function discard(port: CoworkPort, id: string) {
  drop(port, lostOn(port).get(id)?.record);
  lostOn(port).delete(id);
  const given = sessionsOf(port).filter((s) => s.id === id);
  for (const s of given) drop(port, s.record);
  given.forEach(forsake);
  leftOn(port).delete(id);
  for (const s of given) s.reopen?.();
}

// The port is no longer the person's: a signed-out account's. Nothing
// it holds is written or shown again.
export function dropAll(port: CoworkPort) {
  for (const s of sessionsOf(port)) forsake(s);
  leftOn(port).clear();
  lostOn(port).clear();
}

// Who is told as writing comes to be held: an app that must know before
// it is asked to end.
const holding = new Set<() => void>();
const tellHolding = () => holding.forEach((hears) => hears());

// Calls `hears` as a page comes to hold writing not kept, before
// anything is sent. Its release is not told; `holdsAny` says it.
export function onHolding(hears: () => void): () => void {
  holding.add(hears);
  return () => void holding.delete(hears);
}

// Whether anything written through the port is not kept.
export const holdsAny = (port: CoworkPort): boolean =>
  lostOn(port).size > 0 || sessionsOf(port).some(owes);

// Whether the port still holds something of a page that is not kept: a
// host opens that page again where it would otherwise forget the place.
export const holdsUnkept = (port: CoworkPort, id: string): boolean =>
  [...screensOf(port), ...leftOn(port).values()].some(
    (s) => s.id === id && !!unkept(s),
  );

// Writes every edit not yet kept through `port`, of a page on the screen
// or one left behind, and says whether all of them are now: an app asks
// before it closes. It waits no longer than leaving a page does.
export async function keepAll(port: CoworkPort): Promise<boolean> {
  const owing = () => sessionsOf(port).filter(owes);
  let wait: ReturnType<typeof setTimeout> | undefined;
  await Promise.race([
    Promise.all(owing().map((s) => s.keep?.())),
    new Promise((done) => (wait = setTimeout(done, LEAVE_WAIT))),
  ]);
  clearTimeout(wait);
  return !holdsAny(port);
}

// Writes the record of everything not kept, and says whether the draft
// store now holds all of it: an app may close on what it cannot write,
// which the next run shows again. Writing on a page the person lost is
// in memory alone.
export async function noteAll(port: CoworkPort): Promise<boolean> {
  if (!port.drafts || lostOn(port).size > 0) return false;
  const owing = sessionsOf(port).filter(owes);
  await Promise.all(owing.map((s) => note(port, s)));
  return owing.every((s) => s.kept === "kept" && !s.held && !s.gone);
}

// Whether the element is a line of a page, or within one.
const inLine = (of: EventTarget | null) =>
  of instanceof Element && !!of.closest('[contenteditable="true"]');

// How long leaving a page, or closing the app, waits for its last write.
const LEAVE_WAIT = 3000;

// A page as the person has it open, read and written through the port:
// the page, the role the person has on it and its own grants, kept up
// to date as others and bots write. A screen reaches nothing else of
// the data (ADR-0370 decision 2).
//
// A change shows on the screen at once and goes to the port over the
// page's version, one write at a time: what is typed while a write is
// out joins into the next one, so the versions follow each other and a
// slow server is not asked for a write a keystroke. Where the port
// refuses because another writer got there first, the change is put
// onto their page a line at a time, and only a line both changed is
// left to the person (`conflict`).
//
// An edit the port would not keep is never dropped: `leave` tries to
// save it before the person goes elsewhere and asks where it cannot,
// and one left behind all the same is written when its page is opened
// again. It is left with the port, so an app that keeps one port for as
// long as it runs loses nothing by taking a screen down.
export function usePage(
  port: CoworkPort,
  id: string,
  // Hears that a title was kept, which an app's lists of pages show.
  renamed?: () => void,
) {
  const live = useRef<LivePage>(null);
  const [cursors, setCursors] = useState<{
    id: string;
    cursors: PageCursor[];
    body: string;
  } | null>(null);
  const place = useCallback(
    (at: number | null, body: string) => live.current?.place?.(at, body),
    [],
  );
  const people = useMemo(
    () => ({
      cursors: cursors?.id === id ? cursors.cursors : [],
      body: cursors?.id === id ? cursors.body : "",
      place,
    }),
    [cursors, id, place],
  );
  const [page, setPage] = useState<Page | null>(null);
  const [pack, setPack] = useState<{
    id: string;
    role: Role | null;
    // Absent until they are read.
    shares?: Grant[];
  } | null>(null);
  const [fault, setFault] = useState<{ id: string; error: Error } | null>(null);
  const [save, setSave] = useState<SaveState>("saved");
  const [conflict, setConflict] = useState<Conflict | null>(null);
  const [leaving, setLeaving] = useState<{
    id: string;
    session: Session;
  } | null>(null);
  const ses = useRef<Session | null>(null);
  const onRenamed = useRef(renamed);
  useEffect(() => {
    onRenamed.current = renamed;
  });
  const [writing, setWriting] = useState<{
    id: string;
    kept: Keeping | null;
    unplaced: Unplaced[];
  } | null>(null);
  // Counts the times what was on the screen was given up.
  const [opening, setOpening] = useState(0);

  const show = useCallback((s: Session, next: Page) => {
    s.latest = next;
    if (ses.current === s) setPage(next);
  }, []);
  const say = useCallback((s: Session, state: SaveState) => {
    if (ses.current !== s) return;
    // What is said to be going on is said until it is over.
    setSave((was) => (was === "saving" && state === "waiting" ? was : state));
  }, []);

  // Takes the page `fresh` as the base of the change still to be kept,
  // putting that change onto it.
  const settle = useCallback(
    (s: Session, was: Unkept | null, answered: Page) => {
      // An answer that comes after the page was lost brings nothing back.
      if (s.taken) return;
      const fresh = asTyped(answered, was?.base.title, s.latest?.title);
      s.base = fresh;
      s.pending = null;
      s.found = null;
      const rebased = was && rebase(was.base, was.change, fresh);
      if (ses.current === s) setConflict(rebased?.conflict ?? null);
      if (was && rebased?.conflict) {
        const shown = applied(fresh, rebased.take("theirs"));
        s.found = { ...was, rebased, shown, typed: null };
        s.failed = null;
        show(s, shown);
        say(s, "conflict");
        void note(port, s);
        return;
      }
      const mine = rebased?.take("mine") ?? {};
      s.pending = nothing(mine) ? null : mine;
      show(s, applied(fresh, mine));
      void note(port, s);
    },
    [port, show, say],
  );

  const send = useCallback(
    async (s: Session) => {
      while (
        s.pending &&
        !s.quiet &&
        s.latest &&
        !s.failed &&
        !s.found &&
        !s.taken
      ) {
        const change = s.pending;
        const sent = s.latest;
        s.pending = null;
        s.out = change;
        s.hurry = false;
        say(s, "waiting");
        const slow = setTimeout(() => say(s, "saving"), SAVING_AFTER);
        void note(port, s);
        try {
          const next = await port
            .changePage(s.id, change, sent.version)
            .catch((e: unknown) => {
              // The server already holds the page as it was sent.
              if (codeOf(e) === NO_CHANGE) return sent;
              throw e;
            });
          const to =
            s.arrived && s.arrived.version > next.version ? s.arrived : next;
          s.out = null;
          s.arrived = null;
          s.gone = false;
          // A refusal noted before this write was taken is past.
          s.dropped = false;
          void access(port, s.id, true);
          // What was typed while the write was out stays, over what the
          // answer holds of others' writing.
          settle(s, s.pending && { base: sent, change: s.pending }, to);
          if (change.title !== undefined) onRenamed.current?.();
        } catch (e) {
          const was = unkept(s);
          const fresh = s.arrived;
          s.failed = refusalOf(e);
          s.gone = unreachable(e);
          if (s.gone) refused(port, s);
          s.pending = was?.change ?? null;
          s.out = null;
          s.arrived = null;
          if (fresh) settle(s, was, fresh);
          else void note(port, s);
        } finally {
          clearTimeout(slow);
        }
      }
      if (s.found) return;
      if (s.failed && !s.pending) s.failed = null;
      say(s, s.failed ?? (s.pending ? "waiting" : "saved"));
    },
    [port, say, settle],
  );

  // All is kept: goes where the person asked to while it was not.
  const depart = useCallback((s: Session) => {
    const to = s.leaving;
    if (!to || ses.current !== s) return;
    s.leaving = null;
    setLeaving(null);
    to.go();
  }, []);

  // Shows what another writer left, over which nothing here waits.
  const heard = useCallback(
    (s: Session, next: Page) => {
      if (ses.current !== s) return;
      const take = () => {
        // A write that is out is over the page as it was, and its
        // answer says what of it is left to put onto this one.
        if (s.running || s.out || s.found || s.failed) {
          if (unkept(s)) {
            s.missed = true;
            return;
          }
        }
        if (s.latest && next.version < s.latest.version) return;
        const was = unkept(s);
        // Where both changed one thing, the person is not stopped while
        // they type: the write that follows asks them.
        if (was && rebase(was.base, was.change, next).conflict) return;
        settle(s, was, next);
      };
      // What waits to be sent takes it in once the character being
      // composed is in its line.
      if (unkept(s)) composing.after(next, take);
      else take();
    },
    [settle],
  );
  const catchUp = useCallback(
    (s: Session) => {
      if (!s.missed || ses.current !== s || unkept(s)) return;
      s.missed = false;
      port.getPage(s.id).then(
        (next) => heard(s, next),
        // Read again after the next write.
        () => {
          s.missed = true;
        },
      );
    },
    [port, heard],
  );

  // Sends what is due, one write after the other.
  const start = useCallback(
    (s: Session): Promise<void> => {
      if (s.failed || s.found) return Promise.resolve();
      s.running ??= send(s).then(() => {
        s.running = null;
        // Written after the last answer and before this.
        if (s.pending && !s.quiet && !s.failed && !s.found && !s.taken)
          return start(s);
        if (ses.current !== s) park(port, s);
        else if (!unkept(s)) {
          catchUp(s);
          depart(s);
          void s.next?.();
        }
        return undefined;
      });
      return s.running;
    },
    [port, send, depart, catchUp],
  );

  // Sends all that is written now, waiting for no pause.
  const flush = useCallback(
    (s: Session): Promise<void> => {
      settled(s);
      if (s.failed || s.found) return Promise.resolve();
      s.hurry = !!s.pending;
      return start(s);
    },
    [start],
  );

  // Leaves what was typed to be sent at the next pause, which a
  // character being composed puts off, or once it has waited long
  // enough, which it does not: what is finished goes then.
  const hold = useCallback(
    (s: Session) => {
      if (s.failed || s.found || s.hurry) return;
      const pause = s.together ? SAVE_TOGETHER : SAVE_PAUSE;
      const within = s.together ? SAVE_TOGETHER : SAVE_WITHIN;
      const due = () => {
        // Sent meanwhile.
        if (!s.quiet) return;
        settled(s);
        void start(s);
      };
      s.since ??= Date.now();
      clearTimeout(s.quiet);
      clearTimeout(s.cap);
      s.quiet = setTimeout(() => composing.after(s, due), pause);
      s.cap = setTimeout(due, Math.max(0, s.since + within - Date.now()));
      say(s, "waiting");
    },
    [start, say],
  );

  // Sends again what the port would not keep, over the page as it is
  // now: the change is put onto what the server holds, not sent over it.
  const again = useCallback(
    (s: Session): Promise<void> => {
      s.trying ??= (async () => {
        say(s, "saving");
        try {
          const fresh = await port.getPage(s.id);
          if (s.taken) return;
          if (s.base && fresh.version > s.base.version)
            settle(s, unkept(s), fresh);
          s.failed = null;
          s.gone = false;
          s.dropped = false;
          // Nothing is left to write, so no write will say so.
          if (!s.pending && !s.found) void access(port, s.id, true);
        } catch (e) {
          s.failed = refusalOf(e);
          s.gone = unreachable(e);
          if (s.gone) refused(port, s);
          say(s, s.failed);
          return;
        }
        await flush(s);
      })().finally(() => {
        s.trying = null;
      });
      return s.trying;
    },
    [port, flush, settle, say],
  );
  const retry = useCallback(async () => {
    const s = ses.current;
    if (s?.failed) await again(s);
  }, [again]);

  // Puts a change of this opening on its page, to be sent in its turn.
  const put = useCallback(
    (s: Session, change: Change | ((now: Page) => Change)) => {
      if (!s.latest) return;
      const made = typeof change === "function" ? change(s.latest) : change;
      if (nothing(made)) return;
      const typed = typing(s.latest, made);
      show(s, applied(s.latest, made));
      if (s.found) s.found.typed = { ...s.found.typed, ...made };
      else s.pending = { ...s.pending, ...made };
      tellHolding();
      noteSoon(port, s);
      return typed;
    },
    [port, show],
  );

  // Puts the records kept from before onto the page, the oldest first
  // and each after the server has the one before (ADR-0440 decisions 14
  // to 18).
  const restore = useCallback(
    async (s: Session) => {
      if (s.restoring) return;
      s.restoring = true;
      try {
        while (s.queue.length && s.latest && !s.running && !unkept(s)) {
          await s.noting;
          const writing = s.queue[0];
          const page = s.latest;
          const { change, left } = page.trashed
            ? { change: {}, left: whole(writing.draft) }
            : await putBack(writing.draft, writing.version, page, untitled, "");
          if (s.taken) return;
          // Written on, or heard from, while that was worked out.
          if (s.latest !== page || unkept(s)) continue;
          s.queue.shift();
          if (left) s.unplaced.push({ record: writing.id, ...left });
          if (!nothing(change)) {
            // It is written on in its own record, unless that one stays
            // for what has no place.
            if (!left) s.record = writing.id;
            put(s, change);
            void flush(s);
          } else if (!left) drop(port, writing.id);
          s.tell?.();
        }
      } finally {
        s.restoring = false;
      }
    },
    [port, put, flush],
  );
  // Takes from the store what of the page no opening holds already.
  const bring = useCallback(
    async (s: Session) => {
      const kept = await port.drafts?.take(s.id).catch(() => undefined);
      if (ses.current !== s || !kept) return;
      const held = new Set(
        sessionsOf(port)
          .filter((other) => !other.taken)
          .flatMap((other) => [
            other.record,
            ...(other === s ? [] : other.unplaced.map((u) => u.record)),
          ]),
      );
      s.queue = kept.filter((w) => !held.has(w.id));
      await restore(s);
    },
    [port, restore],
  );

  useEffect(() => {
    const s = opened(id);
    ses.current = s;
    s.next = () => restore(s);
    s.keep = () => (s.failed ? again(s) : flush(s));
    s.reopen = () => {
      if (ses.current !== s) return;
      setPage(null);
      setPack(null);
      setFault(null);
      setConflict(null);
      setSave("saved");
      setWriting(null);
      setOpening((n) => n + 1);
    };
    s.tell = () => {
      if (ses.current === s)
        setWriting({ id, kept: s.kept, unplaced: [...s.unplaced] });
    };
    screensOf(port).add(s);
    const watch: LivePage = { close: () => {} };
    live.current = watch;
    // Sharing may be out of reach where the page is not: the page opens,
    // and its grants stay unread.
    const granted = port.listShares(id).catch(() => undefined);
    // What an earlier opening is still writing is waited for, so the
    // page is read as that write left it.
    const prior = leftOn(port).get(id);
    const written = prior?.trying ?? prior?.running;
    let wait: ReturnType<typeof setTimeout> | undefined;
    const read = () => {
      clearTimeout(wait);
      return Promise.all([port.getPage(id), port.roleOn(id), granted]);
    };
    (written
      ? Promise.race([
          written,
          new Promise((done) => (wait = setTimeout(done, LEAVE_WAIT))),
        ]).then(read)
      : read()
    )
      .then(([p, r, sh]) => {
        if (ses.current !== s) return;
        setPack({ id, role: r, shares: sh });
        setFault(null);
        setSave("saved");
        settle(s, takeOver(port, s), p);
        s.tell?.();
        void flush(s);
        if (port.drafts) {
          const told = access(port, id, canEdit(r));
          // A refusal noted earlier holds the records back until cleared.
          if (canEdit(r)) void told.then(() => bring(s));
        }
        const opened = port.openLive(
          id,
          (next) => heard(s, next),
          // Nothing of a page the person may no longer read stays, on the
          // screen or waiting to be written.
          (error) => {
            if (ses.current !== s) return;
            access(port, id, false);
            lose(port, id);
            const was = strand(s);
            if (was) lostOn(port).set(id, was);
            forsake(s);
            setPage(null);
            setPack(null);
            setConflict(null);
            setFault({ id, error });
          },
          (cursors, body) => {
            s.together = cursors.length > 0;
            if (ses.current === s) setCursors({ id, cursors, body });
          },
        );
        watch.close = opened.close;
        watch.place = opened.place;
      })
      .catch((e: unknown) => {
        if (unreachable(e)) {
          access(port, id, false);
          lose(port, id);
        }
        if (ses.current === s)
          setFault({
            id,
            error: e instanceof Error ? e : new Error(String(e)),
          });
      });
    return () => {
      ses.current = null;
      watch.close();
      setCursors(null);
      setLeaving(null);
      // A write still out goes on, and what waits for a pause goes now.
      // What is not kept waits with the port, and one that was refused
      // is tried once more behind the next page.
      if (s.pending && !s.taken) void flush(s);
      park(port, s);
      screensOf(port).delete(s);
      if (s.failed && !s.taken) void again(s);
    };
  }, [port, id, opening, settle, flush, again, heard, restore, bring]);

  useEffect(() => {
    // What waits for a pause goes before the window may.
    const now = () => {
      for (const s of sessionsOf(port)) if (s.pending) void flush(s);
    };
    const warn = (e: BeforeUnloadEvent) => {
      now();
      if ((ses.current && owes(ses.current)) || leftOn(port).size)
        e.preventDefault();
    };
    // A hidden tab may be the last this page sees of the machine.
    const hidden = () => {
      if (document.visibilityState !== "hidden") return;
      now();
      for (const s of sessionsOf(port)) void note(port, s);
    };
    const save = (e: KeyboardEvent) => {
      if (!(e.ctrlKey || e.metaKey) || e.shiftKey || e.altKey) return;
      // By the key too, for a layout that types no Latin letter.
      if (e.key.toLowerCase() !== "s" && e.code !== "KeyS") return;
      e.preventDefault();
      const s = ses.current;
      if (s) void s.keep?.();
    };
    // The focus leaving the lines, for a menu that signs out say, is the
    // person done with them. Where it goes is known once it got there.
    let left: ReturnType<typeof setTimeout> | undefined;
    const out = (e: FocusEvent) => {
      if (!inLine(e.target)) return;
      clearTimeout(left);
      left = setTimeout(() => {
        if (!inLine(document.activeElement)) now();
      });
    };
    addEventListener("beforeunload", warn);
    addEventListener("focusout", out);
    addEventListener("blur", now);
    addEventListener("pagehide", now);
    addEventListener("keydown", save);
    document.addEventListener("visibilitychange", hidden);
    return () => {
      clearTimeout(left);
      removeEventListener("beforeunload", warn);
      removeEventListener("focusout", out);
      removeEventListener("blur", now);
      removeEventListener("pagehide", now);
      removeEventListener("keydown", save);
      document.removeEventListener("visibilitychange", hidden);
    };
  }, [port, flush]);

  // A change made from the page is made from it as it is now, which a
  // screen may not have drawn yet.
  const write = useCallback(
    (change: Change | ((now: Page) => Change)) => {
      const s = ses.current;
      if (!s?.latest) return;
      if (s.leaving) {
        s.leaving = null;
        setLeaving(null);
      }
      const typed = put(s, change);
      if (s.found) return;
      if (typed) hold(s);
      else void flush(s);
    },
    [flush, hold, put],
  );

  // Which of the two the person keeps where their change met another's.
  const resolve = useCallback(
    (keep: "mine" | "theirs") => {
      const s = ses.current;
      if (!s?.found || !s.base) return;
      const next = decided(s.found, s.base, keep);
      const change = between(s.base, next);
      s.found = null;
      s.pending = nothing(change) ? null : change;
      setConflict(null);
      show(s, next);
      void note(port, s);
      if (s.pending) void flush(s);
      else {
        setSave("saved");
        void s.next?.();
      }
    },
    [port, flush, show],
  );

  // Shows the page a change made elsewhere (a restore from the history)
  // has left, and writes on over its version.
  const adopt = useCallback(
    (next: Page) => {
      const s = ses.current;
      if (!s || next.id !== s.id) return;
      const was = unkept(s);
      if (s.out && was) {
        // The write that is out is over the page as it was. Its answer
        // says what of it is left to put onto this one.
        s.arrived = next;
        show(s, applied(next, rebase(was.base, was.change, next).take("mine")));
        return;
      }
      settle(s, was, next);
      void flush(s);
    },
    [settle, flush, show],
  );

  // The page once everything written on it is kept, or null where it
  // cannot be now.
  const saved = useCallback(async (): Promise<Page | null> => {
    const s = ses.current;
    if (!s) return null;
    await (s.failed ? again(s) : flush(s));
    return ses.current === s && !unkept(s) ? s.latest : null;
  }, [again, flush]);

  // Runs a write of the app's own to this page (its views, say) once all
  // that was written is kept, and then writes what `follow` makes of the
  // page that write left. What is typed meanwhile is sent after it, so
  // the two are never made over one version. The whole of it belongs to
  // this opening: it is finished though the person leaves the page.
  // Rejects with NotSaved, writing nothing, where what was written
  // cannot be kept.
  const afterSaves = useCallback(
    async (
      work: () => Promise<Page>,
      follow?: (now: Page) => Change,
    ): Promise<void> => {
      const s = ses.current;
      if (!s) throw new NotSaved();
      if (s.failed) await again(s);
      else await flush(s);
      while (s.running) await s.running;
      if (unkept(s)) throw new NotSaved();
      const done = work().then((page) => {
        if (s.taken) return;
        // A later state heard meanwhile stays.
        if (!s.latest || page.version >= s.latest.version)
          settle(s, unkept(s), page);
        if (follow) put(s, follow);
      });
      const next = async () => {
        s.running = null;
        s.held = false;
        await flush(s);
        if (ses.current !== s) park(port, s);
      };
      s.held = true;
      tellHolding();
      s.running = done.then(next, next);
      return done;
    },
    [port, again, flush, settle, put],
  );

  // Reads the page again, keeping what is written on it.
  const reread = useCallback(async () => {
    const fresh = await port.getPage(id);
    const s = ses.current;
    if (s?.id === id && s.latest && fresh.version > s.latest.version)
      adopt(fresh);
  }, [port, id, adopt]);

  // Goes elsewhere once what the person wrote is kept. Where it cannot
  // be, or not soon, the person is asked (`leaving`), and goes by itself
  // if it is kept before they answer.
  const leave = useCallback(
    async (go: () => void) => {
      const s = ses.current;
      if (!s || !unkept(s)) return go();
      const to = (s.leaving = { go });
      let wait: ReturnType<typeof setTimeout> | undefined;
      await Promise.race([
        s.failed ? again(s) : flush(s),
        new Promise((done) => (wait = setTimeout(done, LEAVE_WAIT))),
      ]);
      clearTimeout(wait);
      if (ses.current !== s || s.leaving !== to) return;
      if (unkept(s)) setLeaving({ id: s.id, session: s });
      else depart(s);
    },
    [again, flush, depart],
  );
  const stay = (s: Session) => {
    s.leaving = null;
    setLeaving(null);
  };

  // Who may reach the page changes at once on the screen, and the port
  // keeps it; where the port refuses, the screen shows what the server
  // holds.
  const mine = pack?.id === id ? pack : null;
  const granted = (shares: Grant[] | undefined) =>
    setPack((p) => (p && p.id === id ? { ...p, shares } : p));
  const readShares = async () => granted(await port.listShares(id));
  const share = async (grants: Grant[], restricted?: boolean) => {
    // A list written over grants nobody read would drop them.
    if (!mine?.shares) throw new Error("the grants are not read");
    granted(grants);
    try {
      await port.setShares(id, grants, restricted);
    } catch (e) {
      granted(await port.listShares(id).catch(() => undefined));
      throw e;
    }
  };

  return {
    page: page?.id === id ? page : null,
    role: mine?.role ?? null,
    shares: mine?.shares ?? [],
    sharesUnread: !!mine && !mine.shares,
    readShares,
    fault: fault?.id === id ? fault.error : null,
    share,
    people,
    save,
    // What became of the record of what is not saved yet, where the app
    // keeps one.
    kept: writing?.id === id ? writing.kept : null,
    // Writing kept from before that has no place on the page, to be
    // shown to the person until they discard it.
    unplaced: (writing?.id === id ? writing.unplaced : []).map((u) => ({
      ...u,
      discard: () => {
        const s = ses.current;
        if (!s) return;
        s.unplaced = s.unplaced.filter((x) => x.record !== u.record);
        drop(port, u.record);
        s.tell?.();
      },
    })),
    conflict,
    retry,
    // Asks before a page is left with an edit that is not kept: null
    // where there is nothing to ask.
    leave,
    leaving:
      leaving?.id === id
        ? {
            stay: () => stay(leaving.session),
            go: () => depart(leaving.session),
          }
        : null,
    resolve,
    adopt,
    saved,
    afterSaves,
    reread,
    setTitle: (title: string) => write({ title }),
    setBlocks: (blocks: Block[]) => write({ blocks }),
    write,
  };
}

// The pages with unsaved writing on this computer, for the person to
// open or discard. Nothing is sent for one that is not opened.
export function useUnsaved(port: CoworkPort) {
  const [pages, setPages] = useState<{ page: string; at: number }[]>([]);
  const read = useCallback(() => {
    port.drafts?.pages().then(setPages, () => undefined);
  }, [port]);
  useEffect(() => {
    read();
    addEventListener("focus", read);
    return () => removeEventListener("focus", read);
  }, [read]);
  return {
    pages,
    discard: async (page: string) => {
      discard(port, page);
      await port.drafts?.discard(page);
      read();
    },
  };
}

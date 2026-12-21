import { useCallback, useEffect, useRef, useState } from "react";

import type { Block, Grant, Page, Role } from "../port/model";
import type { CoworkPort } from "../port/port";
import type { SaveState } from "./header";
import { type Change, type Conflict, type Rebased, rebase } from "./rebase";

export type { Change } from "./rebase";

// One opening of one page: what the person has written and not yet had
// kept belongs to it, so a write that is still out when they go to
// another page ends up on the page it was for and on no other.
interface Session {
  id: string;
  // The page as the port last said it, which `pending` is a change to.
  base: Page | null;
  latest: Page | null;
  pending: Change | null;
  out: boolean;
  failed: boolean;
  // Where the person's change meets another writer's, until they say
  // which to keep.
  found: Rebased | null;
}

const applied = (page: Page, change: Change): Page => ({
  ...page,
  ...(change.title !== undefined && { title: change.title }),
  ...(change.blocks && { blocks: change.blocks }),
});
const nothing = (change: Change) =>
  change.title === undefined && change.blocks === undefined;

// A page as the person has it open, read and written through the port:
// the page, the role the person has on it and its own grants, kept up
// to date as others and bots write. A screen reaches nothing else of
// the data (ADR-0370 decision 2).
//
// A change shows on the screen at once and goes to the port over the
// page's version, one write at a time: what is typed while a write is
// out joins into the next one, so the versions follow each other and a
// slow server is not asked for a write a keystroke.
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
export function usePage(port: CoworkPort, id: string) {
  const [page, setPage] = useState<Page | null>(null);
  const [pack, setPack] = useState<{
    id: string;
    role: Role | null;
    shares: Grant[];
  } | null>(null);
  const [fault, setFault] = useState<{ id: string; error: Error } | null>(null);
  const [save, setSave] = useState<SaveState>("saved");
  const [conflict, setConflict] = useState<Conflict | null>(null);
  const ses = useRef<Session | null>(null);

  const show = useCallback((s: Session, next: Page) => {
    s.latest = next;
    if (ses.current === s) setPage(next);
  }, []);

  // Takes the page `fresh` as the base of the change still to be kept,
  // putting that change onto it.
  const settle = useCallback(
    (s: Session, base: Page, change: Change | null, fresh: Page) => {
      s.base = fresh;
      s.pending = null;
      s.found = null;
      const r = change && rebase(base, change, fresh);
      if (!r) {
        show(s, fresh);
        return;
      }
      if (r.conflict) {
        s.found = r;
        show(s, applied(fresh, r.take("theirs")));
        if (ses.current === s) {
          setConflict(r.conflict);
          setSave("conflict");
        }
        return;
      }
      const mine = r.take("mine");
      s.pending = nothing(mine) ? null : mine;
      show(s, applied(fresh, mine));
    },
    [show],
  );

  const flush = useCallback(
    async (s: Session) => {
      if (s.out || s.failed || s.found) return;
      while (s.pending && s.latest) {
        const change = s.pending;
        const sent = s.latest;
        s.pending = null;
        s.out = true;
        if (ses.current === s) setSave("saving");
        try {
          const next = await port.changePage(s.id, change, sent.version);
          s.out = false;
          if (s.latest && s.latest.version > next.version) {
            // The page was brought to a later one meanwhile.
          } else if (s.pending) {
            // What was typed while the write was out stays, over what
            // the answer holds of others' writing.
            settle(s, sent, s.pending, next);
          } else {
            s.base = next;
            show(s, next);
          }
        } catch {
          s.out = false;
          s.pending = { ...change, ...(s.pending as Change | null) };
          s.failed = true;
          if (ses.current === s) setSave("failed");
          return;
        }
        if (s.found) return;
      }
      if (ses.current === s) setSave("saved");
    },
    [port, show, settle],
  );

  useEffect(() => {
    const s: Session = {
      id,
      base: null,
      latest: null,
      pending: null,
      out: false,
      failed: false,
      found: null,
    };
    ses.current = s;
    const watch = { close: () => {} };
    Promise.all([port.getPage(id), port.roleOn(id), port.listShares(id)])
      .then(([p, r, sh]) => {
        if (ses.current !== s) return;
        s.base = p;
        show(s, p);
        setPack({ id, role: r, shares: sh });
        setFault(null);
        setConflict(null);
        setSave("saved");
        const opened = port.openLive(id, (next) => {
          // The person's own writing is ahead of what the server says
          // until it has been kept.
          if (ses.current !== s || s.out || s.pending || s.failed || s.found)
            return;
          if (s.latest && next.version < s.latest.version) return;
          s.base = next;
          show(s, next);
        });
        watch.close = opened.close;
      })
      .catch((e: unknown) => {
        if (ses.current === s)
          setFault({
            id,
            error: e instanceof Error ? e : new Error(String(e)),
          });
      });
    return () => {
      ses.current = null;
      watch.close();
    };
  }, [port, id, show, flush]);

  const write = useCallback(
    (change: Change) => {
      const s = ses.current;
      if (!s?.latest || s.found) return;
      s.pending = { ...s.pending, ...change };
      show(s, applied(s.latest, change));
      void flush(s);
    },
    [flush, show],
  );

  // Sends again what the port refused, over the page as it is now: the
  // change is put onto what the server holds, not sent over it.
  const retry = useCallback(async () => {
    const s = ses.current;
    if (!s?.failed) return;
    s.failed = false;
    let fresh: Page;
    try {
      fresh = await port.getPage(s.id);
    } catch {
      s.failed = true;
      if (ses.current === s) setSave("failed");
      return;
    }
    if (ses.current !== s) return;
    if (s.base && fresh.version !== s.base.version)
      settle(s, s.base, s.pending, fresh);
    if (s.found) return;
    void flush(s);
  }, [port, flush, settle]);

  // Which of the two the person keeps where their change met another's.
  const resolve = useCallback(
    (keep: "mine" | "theirs") => {
      const s = ses.current;
      if (!s?.found || !s.base) return;
      const change = s.found.take(keep);
      s.found = null;
      s.pending = nothing(change) ? null : change;
      setConflict(null);
      show(s, applied(s.base, change));
      if (s.pending) void flush(s);
      else setSave("saved");
    },
    [flush, show],
  );

  // Shows the page a change made elsewhere (a restore from the history)
  // has left, and writes on over its version.
  const adopt = useCallback(
    (next: Page) => {
      const s = ses.current;
      if (!s || next.id !== s.id) return;
      if (s.out) {
        s.base = next;
        show(s, applied(next, s.pending ?? {}));
        return;
      }
      settle(s, s.base ?? next, s.pending, next);
      if (!s.found) void flush(s);
    },
    [settle, flush, show],
  );

  // Who may reach the page changes at once on the screen, and the port
  // keeps it; where the port refuses, the screen shows what the server
  // holds.
  const share = async (grants: Grant[]) => {
    const set = (shares: Grant[]) =>
      setPack((p) => (p && p.id === id ? { ...p, shares } : p));
    set(grants);
    try {
      await port.setShares(id, grants);
    } catch (e) {
      set(await port.listShares(id));
      throw e;
    }
  };

  const mine = pack?.id === id ? pack : null;
  return {
    page: page?.id === id ? page : null,
    role: mine?.role ?? null,
    shares: mine?.shares ?? [],
    fault: fault?.id === id ? fault.error : null,
    share,
    save,
    conflict,
    retry,
    resolve,
    adopt,
    setTitle: (title: string) => write({ title }),
    setBlocks: (blocks: Block[]) => write({ blocks }),
  };
}

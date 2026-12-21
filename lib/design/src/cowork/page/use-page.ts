import { useCallback, useEffect, useRef, useState } from "react";

import type { Block, Grant, Page, Role } from "../port/model";
import type { CoworkPort } from "../port/port";
import type { SaveState } from "./header";

// What a person's writing changes of a page: its title, its lines, or
// both.
export type Change = { title?: string; blocks?: Block[] };

// A page as the person has it open, read and written through the port:
// the page, the role the person has on it and its own grants, kept up
// to date as others and bots write. A screen reaches nothing else of
// the data (ADR-0370 decision 2).
//
// A change shows on the screen at once and goes to the port over the
// page's version, one write at a time: what is typed while a write is
// out joins into the next one, so the versions follow each other and a
// slow server is not asked for a write a keystroke.
export function usePage(port: CoworkPort, id: string) {
  const [page, setPage] = useState<Page | null>(null);
  const [role, setRole] = useState<Role | null>(null);
  const [shares, setShares] = useState<Grant[]>([]);
  const [fault, setFault] = useState<Error | null>(null);
  const [save, setSave] = useState<SaveState>("saved");
  const latest = useRef<Page | null>(null);
  const pending = useRef<Change | null>(null);
  const out = useRef(false);
  const failed = useRef(false);
  const open = useRef(true);

  const show = useCallback((next: Page | null) => {
    latest.current = next;
    setPage(next);
  }, []);

  const flush = useCallback(async () => {
    if (out.current || failed.current) return;
    while (pending.current && latest.current && open.current) {
      const change = pending.current;
      pending.current = null;
      out.current = true;
      setSave("saving");
      try {
        const next = await port.changePage(
          latest.current.id,
          change,
          latest.current.version,
        );
        // What was typed while the write was out stays; the answer
        // brings the page's new version.
        if (latest.current) {
          const typed = pending.current as Change | null;
          show({
            ...(typed ? latest.current : next),
            version: next.version,
            at: next.at,
            by: next.by,
          });
        }
      } catch {
        pending.current = { ...change, ...(pending.current as Change | null) };
        failed.current = true;
        setSave("failed");
      } finally {
        out.current = false;
      }
      if (failed.current) return;
    }
    if (open.current) setSave("saved");
  }, [port, show]);

  useEffect(() => {
    open.current = true;
    pending.current = null;
    failed.current = false;
    out.current = false;
    latest.current = null;
    let current = true;
    const live = { close: () => {} };
    Promise.all([port.getPage(id), port.roleOn(id), port.listShares(id)])
      .then(([p, r, s]) => {
        if (!current) return;
        show(p);
        setRole(r);
        setShares(s);
        setFault(null);
        setSave("saved");
        const watch = port.openLive(id, (next) => {
          // The person's own writing is ahead of what the server says
          // until it has been kept.
          if (!current || out.current || pending.current) return;
          if (latest.current && next.version < latest.current.version) return;
          show(next);
        });
        live.close = watch.close;
      })
      .catch((e: unknown) => {
        if (current) setFault(e instanceof Error ? e : new Error(String(e)));
      });
    return () => {
      current = false;
      open.current = false;
      live.close();
    };
  }, [port, id, show]);

  const write = useCallback(
    (change: Change) => {
      if (!latest.current) return;
      pending.current = { ...pending.current, ...change };
      show({
        ...latest.current,
        ...(change.title !== undefined && { title: change.title }),
        ...(change.blocks && { blocks: change.blocks }),
      });
      void flush();
    },
    [flush, show],
  );

  // Sends again what the port refused, over the page as it is now.
  const retry = useCallback(async () => {
    failed.current = false;
    try {
      const fresh = await port.getPage(id);
      if (latest.current) show({ ...latest.current, version: fresh.version });
    } catch {
      failed.current = true;
      setSave("failed");
      return;
    }
    void flush();
  }, [port, id, flush, show]);

  // Who may reach the page changes at once on the screen, and the port
  // keeps it; where the port refuses, the screen shows what the server
  // holds.
  const share = async (grants: Grant[]) => {
    setShares(grants);
    try {
      await port.setShares(id, grants);
    } catch (e) {
      setShares(await port.listShares(id));
      throw e;
    }
  };

  return {
    page,
    role,
    shares,
    fault,
    share,
    save,
    retry,
    setTitle: (title: string) => write({ title }),
    setBlocks: (blocks: Block[]) => write({ blocks }),
  };
}

import { useEffect, useState } from "react";

import type { CoworkPort } from "../port/port";
import type { Grant, Page, Role } from "../port/model";

// A page as the person has it open, read through the port: the page,
// the role the person has on it and its own grants, kept up to date as
// others and bots write. A screen reaches nothing else of the data
// (ADR-0370 decision 2).
export function usePage(port: CoworkPort, id: string) {
  const [page, setPage] = useState<Page | null>(null);
  const [role, setRole] = useState<Role | null>(null);
  const [shares, setShares] = useState<Grant[]>([]);
  const [fault, setFault] = useState<Error | null>(null);

  useEffect(() => {
    let current = true;
    const live = { close: () => {} };
    Promise.all([port.getPage(id), port.roleOn(id), port.listShares(id)])
      .then(([p, r, s]) => {
        if (!current) return;
        setPage(p);
        setRole(r);
        setShares(s);
        setFault(null);
        const open = port.openLive(id, (next) => current && setPage(next));
        live.close = open.close;
      })
      .catch((e: unknown) => {
        if (current) setFault(e instanceof Error ? e : new Error(String(e)));
      });
    return () => {
      current = false;
      live.close();
    };
  }, [port, id]);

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

  return { page, role, shares, fault, share };
}

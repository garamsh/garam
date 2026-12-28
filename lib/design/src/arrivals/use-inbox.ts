import { useCallback, useEffect, useRef, useState } from "react";

import type { InboxRead } from "./model";
import type { InboxPort } from "./port";

export interface Lists {
  open: InboxRead;
  done: InboxRead;
}

// Reads as many pages of one list as were asked for, so a later read
// keeps what "more" had added.
async function pages(
  port: InboxPort,
  org: string | undefined,
  done: boolean,
  count: number,
): Promise<InboxRead> {
  let read = await port.read({ org, done });
  for (let page = 1; page < count && read.more; page++) {
    const next = await port.read({ org, done, page: read.more });
    read = { ...next, rows: [...read.rows, ...next.rows] };
  }
  return read;
}

/**
 * The open and the put-away lists of one organization or of all, read
 * again whenever the port says they may have changed. What was read
 * stays on screen while the next read is on its way. `reload` says
 * whether what it read is now shown.
 */
export function useInbox(port: InboxPort, org: string | undefined) {
  const [lists, setLists] = useState<Lists>();
  const [failed, setFailed] = useState<{ error: unknown }>();
  const wanted = useRef({ open: 1, done: 1 });
  // The newest read asked for; an older one that answers late is
  // dropped.
  const asked = useRef(0);

  const reload = useCallback(async () => {
    const mine = ++asked.current;
    try {
      const [open, done] = await Promise.all([
        pages(port, org, false, wanted.current.open),
        pages(port, org, true, wanted.current.done),
      ]);
      if (mine !== asked.current) return false;
      setLists({ open, done });
      setFailed(undefined);
      return true;
    } catch (error) {
      if (mine === asked.current) setFailed({ error });
      return false;
    }
  }, [port, org]);

  useEffect(() => {
    wanted.current = { open: 1, done: 1 };
    void reload();
    return port.subscribe?.(() => void reload());
  }, [port, reload]);

  const more = (which: "open" | "done") => {
    wanted.current[which]++;
    void reload();
  };

  return { lists, failed, reload, more };
}

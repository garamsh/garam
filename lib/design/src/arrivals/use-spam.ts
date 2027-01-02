import { useCallback, useEffect, useRef, useState } from "react";

import type { InboxRow } from "./model";
import type { InboxPort } from "./port";

// How often it is read again: it wakes nobody.
const EVERY = 60_000;

/**
 * What the port takes for spam, read once the Inbox is `ready`: whose
 * folders there are is known by what came too. What was read stays while
 * the next read is on its way or fails.
 */
export function useSpam({ spam }: InboxPort, ready: boolean) {
  const [rows, setRows] = useState<readonly InboxRow[]>([]);
  // The newest read asked for; an older one that answers late is
  // dropped.
  const asked = useRef(0);
  const reload = useCallback(async () => {
    const mine = ++asked.current;
    try {
      const read = await spam?.();
      if (read && mine === asked.current) setRows(read);
    } catch {
      // It is read again in a while.
    }
  }, [spam]);
  useEffect(() => {
    if (!ready) return;
    void reload();
    const every = setInterval(() => void reload(), EVERY);
    return () => clearInterval(every);
  }, [reload, ready]);
  return { rows, reload };
}

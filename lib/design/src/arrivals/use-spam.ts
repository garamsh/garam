import { useCallback, useEffect, useState } from "react";

import type { InboxRow } from "./model";
import type { InboxPort } from "./port";

// How often it is read again: it wakes nobody.
const EVERY = 60_000;

/**
 * What the port takes for spam. What was read stays while the next read
 * is on its way or fails.
 */
export function useSpam({ spam }: InboxPort) {
  const [rows, setRows] = useState<readonly InboxRow[]>([]);
  const reload = useCallback(() => spam?.().then(setRows, () => {}), [spam]);
  useEffect(() => {
    void reload();
    const every = setInterval(() => void reload(), EVERY);
    return () => clearInterval(every);
  }, [reload]);
  return { rows, reload };
}

import { useCallback, useEffect, useState } from "react";

import { useRead } from "../skills/env";

// What `load` answers, read again when the port says tasks may have
// changed.
export function useTasksRead<T>(
  subscribe: ((changed: () => void) => () => void) | undefined,
  load: () => Promise<T>,
) {
  const [stamp, setStamp] = useState(0);
  const changed = useCallback(() => setStamp((n) => n + 1), []);
  useEffect(() => subscribe?.(changed), [subscribe, changed]);
  return useRead(load, stamp);
}

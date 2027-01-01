import { useCallback } from "react";

import type { PageTaskPort } from "./port";
import { useTasksRead } from "./read";

// The tasks a body's lines name, by ID. Absent until they are read, and
// where they could not be: a line is then not yet said to be unreadable.
export function useNamedTasks(port: PageTaskPort | undefined, ids: string) {
  const load = useCallback(async () => {
    if (!port || !ids) return [];
    return port.byIds(ids.split(" "));
  }, [port, ids]);
  const read = useTasksRead(port?.subscribe, load);
  return {
    tasks: read.data && new Map(read.data.map((task) => [task.id, task])),
    failure: read.failure,
  };
}

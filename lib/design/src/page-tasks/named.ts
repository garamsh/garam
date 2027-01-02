import { useCallback } from "react";

import type { PageTaskPort } from "./port";
import { useTasksRead } from "./read";

// The tasks a body's lines name, by ID. Absent until they are read, and
// where they could not be: a line is then not yet said to be unreadable.
export function useNamedTasks(
  port: PageTaskPort | undefined,
  ids: string,
  page?: string,
) {
  const load = useCallback(async () => {
    if (!port || !ids) return [];
    return port.byIds(ids.split(" "));
  }, [port, ids]);
  const read = useTasksRead(port?.subscribe, load);
  // The page's own lines, which say of a task the reader is not in what
  // its page's readers may see.
  const loadLines = useCallback(async () => {
    if (!port?.lines || !page) return undefined;
    return port.lines(page);
  }, [port, page]);
  const lines = useTasksRead(port?.subscribe, loadLines);
  return {
    lines: lines.data && new Map(lines.data.map((line) => [line.id, line])),
    tasks: read.data && new Map(read.data.map((task) => [task.id, task])),
    failure: read.failure,
  };
}

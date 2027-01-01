import { vi } from "vitest";

import type { PageTaskEnv } from "../cowork/env/env";
import { task } from "../task-pages/__tests__/records";
import type { TaskSummary } from "../task-pages/model";
import { makePage } from "./cowork";

// The tasks of a page that answers the tasks given, and keeps what the
// page asked of it.
export function pageTasks(tasks: TaskSummary[] = [task()]) {
  return {
    port: {
      ofPage: vi.fn(async () => tasks),
      byIds: vi.fn(async (ids: readonly string[]) =>
        tasks.filter((one) => ids.includes(one.id)),
      ),
    },
    getPage: vi.fn(async (id: string) => makePage(id)),
    open: vi.fn(),
    make: vi.fn<PageTaskEnv["make"]>(),
    words: { make: "task.make", new: "task.new", shut: "task.shut" },
  } satisfies PageTaskEnv;
}

import type { TaskEnv } from "../env/env";
import type { Task, TaskDraft } from "../port/model";
import { codeOf } from "../port/port";

// How far this device's clock may run ahead of garam's.
const SKEW = 5 * 60_000;

// The task a draft was made as, where a send got no answer: garam takes
// no key that would make sending it again harmless, so it is looked for
// first. It is a page under the draft's page, made as the draft says,
// which no line or other draft names yet.
export async function madeAs(
  port: TaskEnv["port"],
  draft: TaskDraft,
  viewer: string,
  named: ReadonlySet<string>,
): Promise<Task | undefined> {
  const title = draft.title.trim();
  const since = (draft.tried ?? 0) - SKEW;
  for (const child of await port.listPages(draft.page)) {
    if (named.has(child.id) || child.title !== title) continue;
    let task: Task;
    try {
      task = await port.getTask(child.id);
    } catch (error) {
      // A page that is no task.
      if (codeOf(error) === "cowork.task") continue;
      throw error;
    }
    if (
      task.requestedBy.id === viewer &&
      task.assignee.id === draft.assignee &&
      (task.origin ?? "") === (draft.origin ?? "") &&
      task.last.at >= since
    )
      return task;
  }
  return undefined;
}

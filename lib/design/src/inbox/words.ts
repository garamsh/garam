// The words the Inbox's task list draws. Each app keeps its own
// messages files and must hold every one of these.
import type { Stage } from "../cowork/port/model";

export type Word =
  | `cowork.task.stage.${Stage}`
  | "cowork.task.task.myself"
  | "tasks.hideDone"
  | "tasks.more.row"
  | "tasks.noDone"
  | "tasks.noTasks"
  | `tasks.row.${"check" | "decide" | "new" | "working"}`
  | "tasks.tasks"
  | "tasks.unknownSender"
  | "tasks.untitled";

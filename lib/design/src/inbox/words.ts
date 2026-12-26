// The words the Inbox's task list and the task read beside it draw. Each app keeps its own
// messages files and must hold every one of these.
import type { Stage } from "../cowork/port/model";
import type { Refusal } from "../cowork/port/port";

export type Word =
  | `cowork.task.stage.${Stage}`
  | `cowork.task.task.failed.${Refusal}`
  | "cowork.task.task.myself"
  | "tasks.hideDone"
  | "tasks.more.row"
  | "tasks.noDone"
  | "tasks.noTasks"
  | `tasks.row.${"check" | "decide" | "new" | "working"}`
  | "tasks.tasks"
  | "tasks.unknownSender"
  | "tasks.untitled"
  // What the head of a task read beside the list offers.
  | "tasks.finish"
  | "tasks.later"
  | "tasks.reopen"
  | "tasks.resume";

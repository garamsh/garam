import type { ButtonKind, Stage } from "../port/model";
import type { Refusal } from "../port/port";
import type { Problem } from "./draft";

// The words the task screens say. They are apart from `Word`, since an
// app gives them with its tasks (`CoworkEnv.tasks`) and one without
// tasks has none.
export type TaskWord =
  | `stage.${Stage}`
  | "task.writing"
  | "task.shut"
  | "task.me"
  | "task.myself"
  | "task.assignedTo"
  | "task.replyTo"
  | "task.openPage"
  | "task.new"
  | "task.make"
  | "task.title"
  | "task.assignee"
  | "task.text"
  | "task.discard"
  | "task.send"
  | "task.cancel"
  | "task.sending"
  | "task.buttons"
  | "task.button"
  | "task.buttonKind"
  | "task.addButton"
  | "task.removeButton"
  | `button.${ButtonKind}`
  | `task.problem.${Problem}`
  | `task.failed.${Refusal}`
  | "task.unsure"
  | "task.unread"
  | "task.unkept"
  | "question.otherwise"
  | "question.send"
  | "question.tooLong"
  | "question.answered"
  | "question.answeredByMe"
  | "question.withdrawn"
  | "question.unsent"
  | "question.unsentUnread"
  | "question.copy"
  | "question.withdraw";

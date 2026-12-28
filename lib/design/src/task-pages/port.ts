// What the task screens ask of the app's core, for one organization.
// Who may do what is the platform's answer alone.
import type { Answer } from "../arrivals/port";
import type {
  Draft,
  LinkPreview,
  MoveKind,
  Sender,
  TaskDetail,
  TaskRead,
  TaskSummary,
} from "./model";

export interface TaskPort {
  // Every task, open and done: the screen narrows and sorts them, since
  // the platform's list takes neither.
  list(): Promise<TaskRead>;
  get(id: string): Promise<TaskDetail>;
  documents(task: TaskDetail): Promise<readonly LinkPreview[]>;
  // `to` names the new assignee of `assign`.
  move(task: TaskSummary, move: MoveKind, to?: string): Promise<void>;
  remove(task: TaskSummary): Promise<void>;
  answer(task: TaskDetail, question: string, answer: Answer): Promise<void>;
  comment(task: TaskDetail, body: string): Promise<void>;
  link(task: TaskDetail, link: string): Promise<void>;
  // Who a task of this organization may be given to.
  people(): Promise<readonly Sender[]>;
  create(draft: Draft): Promise<void>;
  // The reader's own bots, and handing one a task.
  myBots(): Promise<readonly Sender[]>;
  give(task: TaskDetail, bot: string): Promise<void>;
  // Says tasks may have changed; returns how to stop.
  subscribe?(changed: () => void): () => void;
}

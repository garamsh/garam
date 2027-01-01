// What the task screens ask of the app's core, for one organization.
// Who may do what is the platform's answer alone.
import type { Answer } from "../arrivals/port";
import type {
  Assignable,
  Draft,
  LinkPreview,
  MoveKind,
  Sender,
  TaskDetail,
  TaskRead,
  TaskSummary,
  Unshared,
} from "./model";

export interface TaskPort {
  // Every task, open and done: the screen narrows and sorts them, since
  // the platform's list takes neither.
  list(): Promise<TaskRead>;
  get(id: string): Promise<TaskDetail>;
  documents(task: TaskDetail): Promise<readonly LinkPreview[]>;
  // `to` names the new assignee of `assign`, and `note` says why of a
  // `return`, which is refused without one. Giving a task, here and in
  // `create` and `give`, answers the pages to ask about sharing.
  move(
    task: TaskSummary,
    move: MoveKind,
    to?: string,
    note?: string,
  ): Promise<readonly Unshared[]>;
  // The day as YYYY-MM-DD, empty to take it off.
  setDue(task: TaskDetail, day: string): Promise<void>;
  remove(task: TaskSummary): Promise<void>;
  answer(task: TaskDetail, question: string, answer: Answer): Promise<void>;
  comment(task: TaskDetail, body: string): Promise<void>;
  // Rewrites the title or the words, over `task` as it was read: a
  // field left out stays.
  change(
    task: TaskDetail,
    words: { title?: string; text?: string },
  ): Promise<void>;
  withdraw(task: TaskDetail, question: string): Promise<void>;
  editComment(task: TaskDetail, comment: string, body: string): Promise<void>;
  deleteComment(task: TaskDetail, comment: string): Promise<void>;
  unlink(task: TaskDetail, link: string): Promise<void>;
  link(task: TaskDetail, link: string): Promise<void>;
  // The organization's name, where the reader's own tasks are listed
  // beside its tasks and a new one may be either.
  beside?: string;
  // Who a task of this organization, or one of the reader's own, may be
  // given to.
  people(personal?: boolean): Promise<readonly Assignable[]>;
  create(draft: Draft): Promise<readonly Unshared[]>;
  // The reader's own bots, and handing one a task.
  myBots(): Promise<readonly Sender[]>;
  give(task: TaskDetail, bot: string): Promise<readonly Unshared[]>;
  takeBack(task: TaskDetail): Promise<void>;
  // Lets the task's assignee edit one page it links, and no other. The
  // pages `move`, `create` and `give` answer are those the giver may
  // share: one they may not is left out, and none is not asked about.
  share(task: string, link: string): Promise<void>;
  // Says tasks may have changed; returns how to stop.
  subscribe?(changed: () => void): () => void;
}

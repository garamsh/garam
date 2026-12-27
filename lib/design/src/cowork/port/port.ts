import type {
  AnswerDraft,
  Block,
  Comment,
  CommentDraft,
  CommentList,
  Grant,
  NewTask,
  Page,
  Question,
  Role,
  Task,
  TaskDraft,
  TaskMoveDraft,
  Value,
  Version,
  ViewSort,
  ViewType,
} from "./model";
import type { Draft } from "../page/draft";

// A page or a person a line may name: its ID, its name, and where it is
// among others of that name.
export interface Named {
  id: string;
  name: string;
  where?: string;
  // A file kept as a page (ADR-0388), drawn as a file and not as a page.
  file?: boolean;
}

// The first and the last day of a span, each as `YYYY-MM-DD`.
export interface Days {
  from: string;
  to: string;
}

// Where an app keeps what is written and not sent: on this device, and
// told to nobody. `key` names whoever wrote it and their organization
// beside what it is about, so one account is never given another's. The
// app empties it as the person signs out.
export interface ReplyStore {
  readReply(key: string): Promise<string>;
  keepReply(key: string, text: string): Promise<void>;
  dropReply(key: string): Promise<void>;
}

// What the screens of comments (ADR-0379) reach. An app that has them
// gives them all, in `CoworkEnv.comments`. A call garam refuses rejects
// with an Error that holds garam's `code` beside its `status`.
export interface CommentPort extends ReplyStore {
  // The open conversations or, with `resolved`, the resolved ones, the
  // last said in first, and on the first page the latest comments. With
  // `thread`, that conversation alone and everything said in it.
  listComments(
    page: string,
    options?: { thread?: string; resolved?: boolean; after?: string },
  ): Promise<CommentList>;
  addComment(page: string, draft: CommentDraft): Promise<Comment>;
  // The writer's own alone.
  changeComment(page: string, comment: string, body: string): Promise<Comment>;
  deleteComment(page: string, comment: string): Promise<void>;
  resolveThread(
    page: string,
    thread: string,
    resolved: boolean,
  ): Promise<Comment>;
  // Goes to the page with the conversation a comment is in open.
  openComment(page: string, comment: string): void;
}

// What the screens of tasks (ADR-0377) reach. An app that has them gives
// them all, in `CoworkEnv.tasks` too; one that does not draws no task.
// A call garam refuses rejects with an Error that holds garam's `code`
// beside its `status`. Every call ends: one that gets no answer in the
// time the app gives it rejects with status 0, since a screen waits for
// it with what was sent held shut.
export interface TaskPort extends ReplyStore {
  // The tasks the page's body names. One the person may not read is
  // left out, and its line drawn as a page they may not open.
  listPageTasks(page: string): Promise<Task[]>;
  // Rejects with 400 `cowork.task` for a page that is no task.
  getTask(page: string): Promise<Task>;
  // Every question of the page's task, the first first, those answered
  // and withdrawn included.
  listQuestions(page: string): Promise<Question[]>;
  createTask(task: NewTask): Promise<Task>;
  moveTask(page: string, move: TaskMoveDraft): Promise<Task>;
  // Rejects with QuestionSettled where the question has its answer or
  // was withdrawn.
  answerQuestion(
    page: string,
    question: string,
    answer: AnswerDraft,
  ): Promise<Task>;
  withdrawQuestion(page: string, question: string): Promise<Task>;
  // Goes to the task's page.
  openTask(page: string): void;

  // The tasks being written on a page: kept on this device, told to
  // nobody and emptied as the person signs out.
  readTaskDrafts(page: string): Promise<TaskDraft[]>;
  keepTaskDraft(draft: TaskDraft): Promise<void>;
  dropTaskDraft(id: string): Promise<void>;
}

// Another person in the open page: `id` tells their screens apart,
// `color` which of six is theirs, and `at` where their caret is in the
// body.
export interface PageCursor {
  id: string;
  name: string;
  color: number;
  at: number;
}

export interface LivePage {
  close: () => void;
  // Where the person's caret is in `body`, the page as the screen holds
  // it; null once they are in no line of it.
  place?: (at: number | null, body: string) => void;
}

// One record of a person's writing the server has not taken, as their
// computer keeps it (garam-server ADR-0440).
export interface KeptWriting {
  id: string;
  page: string;
  // The page's version the writing was made over.
  version: number;
  draft: Draft;
}

// What became of a record: "full" where it is past what may be kept,
// "off" where nothing can be kept here.
export type Keeping = "kept" | "full" | "off";

// Where an app keeps unsaved writing through a closed tab and a power
// cut, sealed, for one person in one organization. What to keep and
// when to delete it is the screens' to say; the sealing, the sizes, how
// long it stays and what sign-out deletes are the store's.
export interface DraftStore {
  // Keeps the record, over what it held under that ID.
  keep(writing: KeptWriting): Promise<Keeping>;
  drop(id: string): Promise<void>;
  // The records of a page that no other window holds, oldest first,
  // and this window's to write on from then.
  take(page: string): Promise<KeptWriting[]>;
  // The pages with unsaved writing that may be shown.
  pages(): Promise<{ page: string; at: number }[]>;
  // Deletes all the unsaved writing of a page.
  discard(page: string): Promise<void>;
  // Whether the person may write the page, as the server last said:
  // the store deletes what it holds of a page refused twice, a minute
  // or more apart, and hands nothing of it out in between. It answers
  // true where this call deleted it.
  access(page: string, writes: boolean): Promise<boolean | void>;
}

// The one door the shared Cowork screens reach their data through
// (ADR-0370). The console implements it over platform-sdk-ts and the
// desktop over its Wails bindings; a screen imports neither. Its
// methods follow the page family of ADR-0363 decision 1, and each
// answers in the shapes of `./model`.
//
// A call the server refuses rejects with an Error whose `status` is the
// HTTP status it answered (403 where the person may not, 409 where the
// page has moved on from the version named). One that never reached it
// rejects with status 0, or with the TypeError a fetch throws. A write
// refused because the page already says so has the `code` NO_CHANGE.
export interface CoworkPort extends Partial<TaskPort & CommentPort> {
  // Absent, unsaved writing is in memory alone.
  drafts?: DraftStore;

  // Pages.
  listPages(
    parent: string | null,
    // Without tasks, the port leaves out the pages that are tasks and
    // those under them, as the tree is read; a screen hides none itself.
    // `withoutFiles` does the same with the files under a page
    // (ADR-0388 decision 4).
    options?: {
      trashed?: boolean;
      withoutTasks?: boolean;
      withoutFiles?: boolean;
    },
  ): Promise<Page[]>;
  getPage(id: string): Promise<Page>;
  // `folder` makes it a folder (ADR-0439).
  createPage(
    parent: string | null,
    after?: string,
    options?: { folder?: boolean },
  ): Promise<Page>;
  // Makes a page a folder or back; absent where the app makes none.
  setFolder?(id: string, on: boolean): Promise<Page>;
  changePage(
    id: string,
    change: { title?: string; blocks?: Block[] },
    version: number,
  ): Promise<Page>;
  setPageValues(
    id: string,
    values: Record<string, Value | null>,
  ): Promise<Page>;
  trashPage(id: string): Promise<void>;
  restorePage(id: string): Promise<void>;
  // `confirmed` is the stamp of a change of access the person agreed to
  // before the move.
  movePage(
    id: string,
    parent: string | null,
    after?: string,
    confirmed?: string,
  ): Promise<void>;

  // The page as the person has it open: what others and bots write
  // reaches `onChange` as it happens, and `close` ends the watch. A port
  // that learns the person may no longer read the page says so to
  // `onLost`.
  //
  // A port that tells where other people are in the page calls
  // `onCursors` with all of them and the body their positions are in,
  // and takes the person's own position through `place`.
  openLive(
    id: string,
    onChange: (page: Page) => void,
    onLost?: (error: Error) => void,
    onCursors?: (cursors: PageCursor[], body: string) => void,
  ): LivePage;

  // What # offers as a page's name is typed in a line, and @ as a
  // person's or a bot's: the best few first. Without them the two are
  // letters like any other. No task is among the pages: the title of one
  // named in a line would be written in the body (ADR-0377 decision 9).
  findPages?(query: string): Promise<Named[]>;
  findPeople?(query: string): Promise<Named[]>;

  // Views: a page's children filtered and ordered by the server.
  // A calendar names the days it shows. `next` is what `after` takes to
  // answer the pages that follow, absent after the last.
  queryView(
    id: string,
    view: ViewType,
    options?: { days?: Days; sort?: ViewSort; after?: string },
  ): Promise<{ pages: Page[]; next?: string }>;
  // The pages below a page whose title or words hold `query`; absent
  // where the app cannot search.
  searchUnder?(id: string, query: string): Promise<Named[]>;

  // Shares.
  roleOn(id: string): Promise<Role | null>;
  listShares(id: string): Promise<Grant[]>;
  // Writes the page's grants and, where `restricted` is said, whether
  // only those named reach it.
  setShares(id: string, shares: Grant[], restricted?: boolean): Promise<void>;

  // Versions.
  listVersions(id: string): Promise<Version[]>;
  nameVersion(id: string, at: number, name: string): Promise<void>;
  // Takes the page back to the version made at `at`; with `tree`, the
  // pages under it go back to that moment too.
  revertPage(
    id: string,
    at: number,
    options?: { tree?: boolean },
  ): Promise<Page>;
  // Takes back what `who` changed since the version made at `since`,
  // leaving the others' changes.
  takeBackChanges(id: string, who: string, since: number): Promise<Page>;
}

// Why a write was not kept, as far as a person can act on it.
export type Refusal = "denied" | "stale" | "offline" | "failed";

export function refusalOf(error: unknown): Refusal {
  const status =
    error && typeof error === "object" && "status" in error
      ? error.status
      : undefined;
  if (status === 403) return "denied";
  if (status === 409) return "stale";
  if (status === 0 || (status === undefined && error instanceof TypeError))
    return "offline";
  return "failed";
}

// garam's own name for why it refused a call, where it gave one.
export const codeOf = (error: unknown): string | undefined =>
  error &&
  typeof error === "object" &&
  "code" in error &&
  typeof error.code === "string"
    ? error.code
    : undefined;

export const NO_CHANGE = "document.no_change";

// An answer refused because the question has one already or was
// withdrawn, with the question as it stands.
export class QuestionSettled extends Error {
  readonly status = 409;
  constructor(readonly question: Question) {
    super("the question was answered or withdrawn");
  }
}

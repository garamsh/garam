// The shapes the shared Cowork screens draw: a page under a parent, its
// lines, the values its sheet defines for its children, who may do what
// with it and the versions it keeps (garam-server ADR 0356, garam ADR
// 0363). A port answers in these; each app maps its own source onto
// them.

import type { AnsweredLook } from "../../lib/bot-look";

export type Kind =
  | "text"
  | "number"
  | "checkbox"
  | "date"
  | "person"
  | "people"
  | "status"
  | "select"
  | "relation";

export const STATUSES = [
  "planned",
  "doing",
  "waiting",
  "review",
  "done",
] as const;
export type Status = (typeof STATUSES)[number];

export interface Option {
  id: string;
  name: string;
}

export interface PropDef {
  id: string;
  name: string;
  // "unknown" is a kind this build has no screen for: its value is
  // shown as far as it can be, and never written.
  kind: Kind | "unknown";
  options?: Option[];
  // One every page has, which no sheet defines: it is not moved.
  builtin?: boolean;
  // A date that holds days only, as the built-in due does.
  day?: boolean;
}

// A date is a span, as ADR-0363 decision 4 has it: a start and an
// optional end, each a `YYYY-MM-DD` day or a `YYYY-MM-DDTHH:mm` time.
export interface Span {
  start: string;
  end?: string;
}

// A person is a person's ID and people a list of them, a status one of
// STATUSES, a select an option's ID and a relation a page's ID.
export type Value = string | number | boolean | null | Span | string[];

export type BlockType =
  | "p"
  | "h1"
  | "h2"
  | "h3"
  | "bullet"
  | "number"
  | "todo"
  | "quote"
  | "divider"
  | "page"
  // A question's line of an older body, which draws nothing and is kept
  // (ADR-0475 decision 8).
  | "question"
  // A task of the base where the body names one; `ref` is its ID.
  | "task"
  | "bot"
  | "canvas"
  | "table"
  | "file"
  // A quote drawn as a note, with a lightbulb.
  | "note"
  // The marks of a group of columns (ADR-0437): each a line of the
  // body, drawn as no line where it is part of a group.
  | "columns"
  | "column"
  | "columnsEnd"
  // Where the pages inside the page are drawn (ADR-0437).
  | "collection"
  // A line the screens draw nothing for and keep as it is: a bot's
  // mark in the body. Its Markdown is in `source`.
  | "hidden";

export interface Block {
  id: string;
  type: BlockType;
  // Inline HTML of what the editor makes: b, i, s, code, br, a link and
  // the chip of a page or a person.
  text: string;
  // The Markdown this line was read from and, in a numbered list, its
  // place in the run. It is written back as it is for as long as the
  // line says the same.
  source?: { markdown: string; place: number };
  checked?: boolean;
  // A page block's page, a task block's task, or a question block's.
  ref?: string;
  // Set on a page block whose page is a task: its title is not written
  // in the body, whose readers may not all read the task (ADR-0377).
  task?: true;
  // A bot block: who was asked, what, and whether it is done.
  bot?: {
    who: string;
    ask: string;
    state: "asking" | "working" | "done";
    // A finished task: how many lines it wrote, and when it ended.
    lines?: number;
    doneAt?: number;
  };
  by: string;
  // A table: its header row first, then its rows, each cell as a
  // line's text is, and how each column is aligned: "", ":--", "--:"
  // or ":-:".
  rows?: string[][];
  align?: string[];
  // A canvas: what was drawn on it, one SVG path a stroke.
  strokes?: string[];
  // A file line of an older body, which holds no bytes: only its name
  // is drawn. A file kept now is a page line (ADR-0387 decision 1).
  // onPC is a file that stays on the page owner's PC, which a shared
  // page's copy names and does not hold.
  file?: { name: string; onPC?: boolean };
  // The bot writing this line now: the server's few-minute mark that
  // keeps a second bot off it. A person sees it and is not stopped.
  writing?: string;
}

export type ViewType = "list" | "table" | "board" | "calendar";

// What a person, a bot or a team may do with a page.
export const ROLES = ["view", "comment", "edit", "manage"] as const;
export type Role = (typeof ROLES)[number];

export interface Grant {
  // A person's, a bot's or a team's ID: one rule for each.
  who: string;
  role: Role;
  // The grant reaches its page and none of the pages under it (ADR-0377).
  // Read with the grant and written back with it.
  pageOnly?: boolean;
}

// Who manages a page. `partial` where more might than were asked about.
export interface Managers {
  who: string[];
  partial?: boolean;
}

// The order a folder's list is in (ADR-0388 decision 7): the one people
// dragged it into, or by a fact of each page. The choice is the
// person's and is never written in the sheet.
export interface ViewSort {
  by: "order" | "title" | "changed" | "type" | "size";
  desc?: boolean;
}

export interface Page {
  id: string;
  // The page's version: a write names the one it was made over, and the
  // answer holds the next (ADR-0363 decision 1).
  version: number;
  parent: string | null;
  title: string;
  blocks: Block[];
  values: Record<string, Value>;
  // Who set each value last.
  valueBy: Record<string, string>;
  // The properties of this page's children.
  sheet: PropDef[];
  // The properties this page alone has, which its children do not.
  own?: PropDef[];
  view: ViewType;
  // Shows the children as a collection even before there are any: set
  // where someone put a view on the page, not for the view or the
  // properties every page is answered with.
  collection: boolean;
  group?: string;
  dateProp?: string;
  // A board's columns in the order they were dragged into.
  columns?: string[];
  order: number;
  by: string;
  at: number;
  trashed?: boolean;
  // A folder (ADR-0388), which the app sets as `IsFolder` of lib/cowork
  // rules: the sheet marks the page, at any depth (ADR-0439). No screen
  // works it out again.
  folder?: boolean;
  // The page garam keeps for the organization's skills (ADR-0429),
  // which every screen calls by its own word. It is not renamed, moved
  // or deleted.
  reserved?: "skills";
  // The file a file page holds.
  file?: { type: string; size: number };
  // Shared with anybody but the viewer, where the app is told without
  // reading `share`: what the tree marks.
  shared?: boolean;
  // Who may do what here. Absent, the page takes its parent's grants.
  share?: Grant[];
  // Set where this page narrows what the organization's members get:
  // only the grants here reach it.
  restricted?: boolean;
  // The page above that narrows this one too, where the app is told.
  restrictedBy?: string;
  // How its conversations stand; absent where the app keeps none.
  commentsState?: CommentsState;
  // Anyone with the link may read it.
  publicLink?: boolean;
  // The role the organization's members have on this page and the
  // pages under it, where it differs from the organization's default.
  orgRole?: Role;
}

// A page as it stood. One is kept after every five minutes of
// changes or every 50 changed lines, whichever comes first, and one
// whenever someone names it.
export interface Version {
  at: number;
  // Who changed the page since the version before, the last first.
  by: string;
  authors: string[];
  // The work the change was for: a bot's task, or a restore.
  cause?: string;
  // Those of `authors` that wrote on an errand, with whose it was.
  errands?: { bot: Party; for: Party }[];
  // A name someone gave this version.
  tag?: string;
  // Where a bot's task starts and ends: the history shows the versions
  // between as one line.
  task?: "start" | "end";
  title: string;
  blocks: Block[];
  values: Record<string, Value>;
}

// The pages a screen holds, by ID: what a step of the undo history
// reads and writes.
export interface Pages {
  pages: Record<string, Page>;
}

// Someone a task or a comment names, in the name garam knows them by,
// which is empty where it keeps none.
export interface Party {
  id: string;
  name: string;
  bot: boolean;
  // A bot's on an errand, as it was when it was picked.
  look?: AnsweredLook | null;
}

// Where a task stands for whoever reads it (ADR-0377 decision 2).
export const STAGES = [
  "yours",
  "delivered",
  "doing",
  "waiting",
  "done",
] as const;
export type Stage = (typeof STAGES)[number];

export type TaskMoveKind =
  | "assign"
  | "take"
  | "progress"
  | "wait"
  | "ask"
  | "return"
  | "finish"
  | "reopen";

// How much an answer's button stands out. Its colour is the screen's.
export const BUTTON_KINDS = ["primary", "default", "danger"] as const;
export type ButtonKind = (typeof BUTTON_KINDS)[number];

// An answer a question offers. It picks that answer and runs nothing.
export interface TaskButton {
  label: string;
  kind: ButtonKind;
  note?: string;
}

export interface QuestionDraft {
  text: string;
  buttons: TaskButton[];
}

// One of the question's buttons by its place, or one's own words.
export type AnswerDraft = { button: number } | { words: string };

export type Answer = { by: Party; at: number } & (
  { button: number; label: string } | { words: string }
);

// A question sent with a task. It is not changed once sent.
export interface Question extends QuestionDraft {
  id: string;
  by: Party;
  at: number;
  // Whether it is open and the person may answer it now.
  yours: boolean;
  withdrawnAt?: number;
  answer?: Answer;
}

// One thing that happened to a task.
export interface TaskMove {
  id: string;
  move: TaskMoveKind | "answer" | "withdraw" | "unassign" | "change";
  by: Party;
  at: number;
  status: Status;
  to?: Party;
  note?: string;
  question?: string;
}

// A page with an assignee, as a task (ADR-0377). It holds none of the
// page's body.
export interface Task {
  // Empty for a task of a personal Cowork.
  org: string;
  orgName: string;
  page: string;
  title: string;
  status: Status;
  stage: Stage;
  assignee: Party;
  requestedBy: Party;
  accountable?: Party;
  next?: Party;
  due?: Span;
  origin?: string;
  last: TaskMove;
  // The question answered last, with its answer.
  answered?: Question;
  // How many of its questions are open.
  questions: number;
  // The moves the person may make now.
  moves: TaskMoveKind[];
  later?: number;
  doneAt?: number;
}

export interface TaskMoveDraft {
  move: TaskMoveKind;
  // The task's last move as the person saw it; empty for an `assign` of
  // a page that is no task yet.
  over: string;
  to?: string;
  note?: string;
  ask?: QuestionDraft;
}

// A task as it is sent. garam knows nothing of it before.
export interface NewTask {
  title: string;
  // Markdown.
  body?: string;
  ask?: QuestionDraft;
  assignee?: string;
  due?: string;
  parent?: string;
  origin?: string;
}

// A task being written on a page: kept on this device, for its writer
// alone, until it is sent.
export interface TaskDraft {
  id: string;
  // Who writes it and in which organization: it is shown to nobody else
  // who signs in on this device.
  writer: string;
  // The page it is written on, and the line it stands after there. A
  // body read again may give that line another ID: its text then tells
  // it, and its place among the lines where the text does not.
  page: string;
  after: { id: string; text: string; at: number };
  title: string;
  assignee: string;
  text: string;
  buttons: TaskButton[];
  // What it is made from: a comment, as `comment/<page>/<comment>`.
  origin?: string;
  // When it was first sent with no answer yet: the task may have been
  // made all the same.
  tried?: number;
  // The task it was sent as, where its line is not in the body yet.
  sent?: string;
}

// What tells a reader of a page that its comments changed: the revision
// moves with every one of them (ADR-0379 decision 13).
export interface CommentsState {
  // How many conversations are open.
  open: number;
  revision: number;
}

// One thing said about a page. Its body is its writer's words.
export interface Comment {
  id: string;
  // The conversation it is in, by its first comment's ID.
  thread: string;
  by: Party;
  // The assignee whose errand the bot that wrote it was on.
  for?: Party;
  // Markdown, with a mention as `[@name](person:<id>)`; empty where it
  // was deleted.
  body: string;
  at: number;
  editedAt?: number;
  // Set on the first of a conversation that was deleted and still has
  // replies.
  deleted?: boolean;
  // On the first of a conversation, who resolved it; absent while it is
  // open.
  resolved?: { by: Party; at: number };
  // Whom it mentions that may not read the page, by ID. Only the answer
  // to the write that mentions them holds it.
  unreached?: string[];
}

// The words a conversation is on, with where they stand now in the body
// in UTF-16 code units. Without `start` they are gone from it.
export interface Place {
  quote: string;
  start?: number;
  end?: number;
}

// A conversation; one without a place is about the page as a whole.
export interface Thread {
  id: string;
  first: Comment;
  // How many comments it holds.
  count: number;
  lastAt: number;
  place?: Place;
  // Set on one that is on this PC alone while its page is shared
  // (ADR-0379 decision 12). garam knows of none.
  unshared?: true;
}

export interface CommentList {
  threads: Thread[];
  comments: Comment[];
  // The page's version the places are in, and the revision it was read
  // at.
  version: number;
  revision: number;
  // Reads what follows; absent at the end.
  next?: string;
}

// Words of the body exactly as its Markdown holds them, and where they
// start in the version the person was shown.
export interface PlaceDraft {
  quote: string;
  version: number;
  at: number;
}

// A comment as it is sent: a reply in `thread`, or the first of a new
// conversation on `place` or on the page as a whole.
export interface CommentDraft {
  body: string;
  thread?: string;
  place?: PlaceDraft;
}

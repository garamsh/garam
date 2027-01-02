// What the task screens draw of garam's own records (ADR-0475): the
// shapes of `api/openapi.yaml` in the names the screens use.
import type { AskButton, Outcome, Sender, Space } from "../arrivals/model";
import type { Stage } from "../cowork/port/model";

export type { AskButton, LinkPreview, Sender, Space } from "../arrivals/model";
export type { Stage };

// The moves a person makes on these screens. A bot's own, such as
// asking, are not offered.
export type MoveKind = "take" | "return" | "finish" | "reopen" | "assign";

// How a bot's start on the task stands (ADR-0481). The values are
// open: a state the screens do not know draws nothing.
export interface TaskStart {
  state: string;
  // Of `waiting`, what holds it, where the reader may be told.
  reason?: string;
  // Since when the state holds.
  since?: string;
  // When a held one is to start.
  until?: string;
}

// One who has a task, and whether that is the reader.
export type Holder = Sender & { you?: boolean };

// Where a task came from: a page, or a chat, and with whom where the
// app knows.
export type TaskSource =
  { kind: "page"; title: string } | { kind: "chat"; with?: string };

export interface TaskSummary {
  id: string;
  title: string;
  stage: Stage;
  // Who is responsible for it.
  assignee: Holder;
  // Who works on it beside them (ADR-0521).
  helpers?: readonly Holder[];
  source?: TaskSource;
  requestedBy: Sender;
  due?: string;
  // When it last changed.
  changed: string;
  // The moves the reader may make, as garam says.
  moves: readonly string[];
  deletes: boolean;
  // One of the reader's own, which no organization has.
  personal?: boolean;
  start?: TaskStart;
}

export interface Question {
  id: string;
  text: string;
  buttons: readonly (AskButton & { note?: string })[];
  by: Sender;
  at: string;
  // Whether the reader is the one to answer.
  yours: boolean;
  // Whether somebody outside the organization may have had words in it.
  outside?: boolean;
  outcome?: Outcome;
  // Present where the reader may take it back: who could answer it, and
  // whether the task is then the reader's to go on with.
  withdrawal?: { answerer: Sender; resumes: boolean };
}

export interface Comment {
  id: string;
  by: Sender;
  at: string;
  body: string;
  // Whether the reader wrote it, and whether they may delete it.
  mine?: boolean;
  deletable?: boolean;
}

// One thing that happened to a task.
export interface Happened {
  id: string;
  move:
    | MoveKind
    | "progress"
    | "wait"
    | "ask"
    | "answer"
    | "withdraw"
    | "unassign"
    | "change";
  // Absent where garam made it itself.
  by?: Sender;
  to?: Sender;
  at: string;
  note?: string;
}

export interface TaskDetail extends TaskSummary {
  // Whose the task is, as its card beside a page says it.
  space?: Space;
  text?: string;
  // The words could not be read.
  unreadable?: boolean;
  links: readonly string[];
  questions: readonly Question[];
  // Whether there are questions that are not here, the latest asked.
  moreQuestions?: boolean;
  comments: readonly Comment[];
  // Whether the reader may change the day it is due.
  redates: boolean;
  // Whether the reader may link a page.
  writes: boolean;
  // Whether the reader may rewrite its title and words, and take a link
  // off it. `version` is what either is made over.
  edits?: boolean;
  unlinks?: boolean;
  version?: number;
  history?: readonly Happened[];
  // Whether there are earlier moves, or later comments, not here.
  moreHistory?: boolean;
  moreComments?: boolean;
  // Whether a bot of the reader's has it, which they may take back.
  takesBack?: boolean;
  // Whether the reader may give it to a bot of their own.
  givable: boolean;
}

export interface TaskRead {
  tasks: readonly TaskSummary[];
  // There are tasks the list leaves out.
  more?: boolean;
  // The organizations or places that could not be read, by name.
  unread: readonly {
    id: string;
    name: string;
    // `moving`: its tasks are being moved, and reading again after
    // retryAfter seconds may answer them.
    why: "failed" | "old" | "moving";
    retryAfter?: number;
  }[];
}

// A linked page the assignee cannot read and the giver may share.
export interface Unshared {
  link: string;
  title: string;
  // The assignee's name, who would be given the page.
  to: string;
}

export interface Draft {
  // Drawn once, so the same request sent again makes no second task.
  id: string;
  title: string;
  text?: string;
  assignee?: string;
  // A day as YYYY-MM-DD.
  due?: string;
  links: readonly string[];
  buttons: readonly AskButton[];
  // Whether it is made as one of the reader's own.
  personal?: boolean;
  // The page it is made in, whose readers see its line, and who works
  // on it beside the assignee (ADR-0521).
  madeIn?: string;
  helpers?: readonly string[];
}

// One a task may be given to, and whether that is the reader.
export type Assignable = Sender & { you?: boolean };

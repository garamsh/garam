// What these screens draw of garam's own records (ADR-0475): the
// shapes of `api/openapi.yaml` in the names the screens use. The app
// that mounts a screen reads them and maps them to these.
import type { AnsweredLook } from "../lib/bot-look";
import type { BotStatus } from "../components/status-mark";

export interface Sender {
  id: string;
  name: string;
  bot: boolean;
  look?: AnsweredLook | null;
  status?: BotStatus | null;
  // The team the sender is said to be of, under an open row's head.
  team?: string;
  // One from outside, whose name is their own claim.
  outside?: boolean;
}

// The organization a row or a task is in. `own` is the reader's space,
// which a bot of their own is in.
export interface Space {
  id: string;
  name: string;
  own?: boolean;
}

export type ButtonKind = "primary" | "default" | "danger";

export interface AskButton {
  label: string;
  kind: ButtonKind;
}

export type PreviewState = "read" | "hidden" | "off" | "unavailable";

export interface LinkPreview {
  link: string;
  state: PreviewState;
  title?: string;
}

export type RowKind =
  "task" | "question" | "mail" | "request" | "event" | "company";

export type RowWhat =
  | "assign"
  | "take"
  | "progress"
  | "wait"
  | "ask"
  | "answer"
  | "withdraw"
  | "return"
  | "finish"
  | "reopen"
  | "unassign"
  | "change"
  | "comment"
  | "question"
  | "mention"
  | "reply"
  | "shared"
  | "gone"
  | "mail"
  | "announcement"
  // An email a bot got from outside, and what is told of its email.
  | "email"
  | "email_notice"
  | "permission"
  | "send"
  | "seat"
  | "connector"
  // Something done with the organization's data, which the title says.
  | "company"
  // A page written apart from the task made of it.
  | "diverged";

// What one line sent from a row becomes, or nothing.
export type ReplyKind = "answer" | "comment" | "page" | "mail" | "none";

export interface Outcome {
  by?: Sender;
  at: string;
  takenBack: boolean;
  label?: string;
  // Of a question that took several, the buttons taken.
  picked?: readonly string[];
  words?: string;
  // What holds from then on, such as what an allowed request lets the
  // bot do.
  note?: string;
}

export interface InboxRow {
  id: string;
  // None for a row of the reader's own space.
  space?: Space;
  at: string;
  kind: RowKind;
  link: string;
  what: RowWhat;
  from?: Sender;
  // Read from what the row links; empty where it cannot be read.
  title: string;
  line?: string;
  turn: boolean;
  ask?: {
    // A task's question, drawn as a card where its words are here.
    text?: string;
    context?: string;
    multiple?: boolean;
    buttons: readonly (AskButton & { note?: string })[];
    // What a press leads to, under the buttons.
    note?: string;
  };
  outcome?: Outcome;
  // A task the reader may finish from the row.
  finishable?: boolean;
  reply: ReplyKind;
  // A conversation that can no longer be answered, by whom it is with.
  closed?: "person" | "bot";
  preview: PreviewState;
  // What "open" leads to: the task, the page or the chat.
  opens?: "task" | "page" | "chat";
  read: boolean;
  done: boolean;
  // What of the app's own the row is of, which the app draws in the
  // answer's place: such a row holds no button.
  held?: { source: string; id: string };
  // Until when the reader put the row off.
  later?: string;
}

// A task the reader is the assignee of, neither done nor with another
// to review: their turn until it ends, whether a row says so or not.
export interface OwnTask {
  link: string;
  space?: Space;
  at: string;
  // Who asked for it.
  from: Sender;
  title: string;
  // Where the work stands once begun: absent on one not yet begun.
  begun?: "doing" | "waiting";
}

export interface InboxRead {
  rows: readonly InboxRow[];
  mine: readonly OwnTask[];
  // The organizations to narrow by, each with what waits there.
  orgs: readonly { id: string; name: string; yours: number }[];
  // How many wait in the reader's turn over every organization, said
  // over that part and beside the menu.
  yours: number;
  // The organizations that could not be read, and those whose server has
  // yet to move its tasks, by name.
  unread: readonly {
    id: string;
    name: string;
    // `moving`: its tasks are being moved, and reading again after
    // retryAfter seconds may answer them.
    why: "failed" | "old" | "moving";
    retryAfter?: number;
  }[];
  more?: string;
}

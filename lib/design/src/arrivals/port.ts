// What these screens ask of the app's core. Each app answers it its
// own way; who may do what is the platform's answer alone.
import type { InboxRead, InboxRow, LinkPreview, Sender, Space } from "./model";

export interface Answer {
  // The button's place from 0, or words, and not both.
  button?: number;
  words?: string;
}

// A mark left out stays as it was. `later` is the time a row is put off
// until, and empty takes that back.
export interface Marks {
  read?: boolean;
  done?: boolean;
  later?: string;
}

// What a line is answered with.
export type Answering = Pick<InboxPort, "answer" | "reply" | "finish">;

// Whom a new message goes to, with the organization they are of.
export type Recipient = Sender & {
  space?: Space;
  // The organization the send is made under, none for a bot of this
  // device. One who is in two is listed once for each.
  org?: string;
};

export interface Reached {
  // Those a message reaches now, in the order they are offered.
  list: readonly Recipient[];
  // Says there may be more than those listed, as where some were not
  // read.
  partial?: boolean;
  // The names of the organizations whose people were not read.
  unread?: readonly string[];
  // Why no organization's people were read; the rest of the list
  // stands.
  failed?: unknown;
}

export interface Composing {
  // Those whose name holds `query`, and no one a message does not
  // reach.
  // `early` is told those known before the rest have answered, never
  // after the answer.
  recipients(query: string, early?: (read: Reached) => void): Promise<Reached>;
  // A send made again under its `requestId` arrives once.
  send(to: Recipient, body: string, requestId: string): Promise<void>;
}

// One message of an exchange.
export interface Message {
  id: string;
  from: Sender;
  // Says the reader wrote it.
  mine?: boolean;
  at: string;
  // Markdown, or with `plain` text shown as it was written.
  text: string;
  plain?: boolean;
  // A warning on the sender, such as one of no organization of the
  // reader's, and whether the words wait to be asked for.
  mark?: string;
  folded?: boolean;
  // The organizations the message is of.
  organizations?: readonly string[];
}

export interface InboxPort {
  // The rows not put away, or with `done` those that were, of one
  // organization or of all. `page` reads on from a read's `more`.
  read(query: {
    org?: string;
    done: boolean;
    page?: string;
  }): Promise<InboxRead>;
  // What is taken for spam, which stands at the list's very end and is
  // no news. Without it there is none.
  spam?(): Promise<readonly InboxRow[]>;
  // The pages a row's task or card links, by the reader's own right.
  documents(row: InboxRow): Promise<readonly LinkPreview[]>;
  answer(row: InboxRow, answer: Answer): Promise<void>;
  // One line that is not an answer to a question: a comment on the task,
  // a reply on the page or a mail back.
  // One sent again under the same `requestId` arrives once.
  reply(row: InboxRow, line: string, requestId?: string): Promise<void>;
  finish(row: InboxRow): Promise<void>;
  // The reader's own marks, as `markMyInbox` takes them.
  mark(ids: readonly string[], marks: Marks): Promise<void>;
  // The exchange a mail row is one of, oldest first. Without it such a
  // row shows its own line alone.
  thread?(row: InboxRow): Promise<readonly Message[]>;
  // The part of that exchange older than `thread` answered: whether
  // there is one, and reading one more of it, which `thread` then holds.
  earlier?: {
    has(row: InboxRow): boolean;
    read(row: InboxRow): Promise<void>;
  };
  // Writing a new message. Without it the list offers none.
  compose?: Composing;
  // Says the lists may have changed; returns how to stop.
  subscribe?(changed: () => void): () => void;
}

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
export type Recipient = Sender & { space?: Space };

export interface Composing {
  // Those a message reaches now, and no one else.
  recipients(): Promise<readonly Recipient[]>;
  send(to: string, body: string): Promise<void>;
}

export interface InboxPort {
  // The rows not put away, or with `done` those that were, of one
  // organization or of all. `page` reads on from a read's `more`.
  read(query: {
    org?: string;
    done: boolean;
    page?: string;
  }): Promise<InboxRead>;
  // The pages a row's task or card links, by the reader's own right.
  documents(row: InboxRow): Promise<readonly LinkPreview[]>;
  answer(row: InboxRow, answer: Answer): Promise<void>;
  // One line that is not an answer to a question: a comment on the task,
  // a reply on the page or a mail back.
  reply(row: InboxRow, line: string): Promise<void>;
  finish(row: InboxRow): Promise<void>;
  // The reader's own marks, as `markMyInbox` takes them.
  mark(ids: readonly string[], marks: Marks): Promise<void>;
  // Writing a new message. Without it the list offers none.
  compose?: Composing;
  // Says the lists may have changed; returns how to stop.
  subscribe?(changed: () => void): () => void;
}

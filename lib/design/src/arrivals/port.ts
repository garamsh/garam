// What these screens ask of the app's core. Each app answers it its
// own way; who may do what is the platform's answer alone.
import type { InboxRead, InboxRow, LinkPreview } from "./model";

export interface Answer {
  // The button's place from 0, or words, and not both.
  button?: number;
  words?: string;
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
  markRead(ids: readonly string[]): Promise<void>;
  // Says the lists may have changed; returns how to stop.
  subscribe?(changed: () => void): () => void;
}

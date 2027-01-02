// What a page's tasks ask of the app's core, for whose tasks the page's
// are: an organization's, or the reader's own.
import type { Assignable, TaskSummary } from "../task-pages/model";

// All that a reader of a page is told of a task made in it (ADR-0521).
export type PageLine = Pick<
  TaskSummary,
  "id" | "title" | "stage" | "assignee" | "helpers" | "due"
>;

// A line of words given as a task. The first holder is responsible.
export interface LineGiven {
  page: { id: string; title: string };
  title: string;
  holders: readonly string[];
}

export interface PageTaskPort {
  // The tasks that link the page and the reader is in. Nothing is said
  // of others (ADR-0475 decision 14).
  ofPage(page: string): Promise<readonly TaskSummary[]>;
  // Those of the tasks a body names that the reader is in.
  byIds(ids: readonly string[]): Promise<readonly TaskSummary[]>;
  // The lines of the tasks made in a page, for whoever reads it. Absent
  // where the app keeps none; it rejects where the server keeps none.
  lines?(page: string): Promise<readonly PageLine[]>;
  // Whom a line may be given to, and the giving, which answers the ID of
  // the task it made. A line is given only where both are here and
  // `lines` was answered.
  holders?(): Promise<readonly Assignable[]>;
  assign?(line: LineGiven): Promise<string>;
  // Says tasks may have changed; returns how to stop.
  subscribe?(changed: () => void): () => void;
}

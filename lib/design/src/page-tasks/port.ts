// What a page's tasks ask of the app's core, for whose tasks the page's
// are: an organization's, or the reader's own.
import type { TaskSummary } from "../task-pages/model";

export interface PageTaskPort {
  // The tasks that link the page and the reader is in. Nothing is said
  // of others (ADR-0475 decision 14).
  ofPage(page: string): Promise<readonly TaskSummary[]>;
  // Those of the tasks a body names that the reader is in.
  byIds(ids: readonly string[]): Promise<readonly TaskSummary[]>;
  // Says tasks may have changed; returns how to stop.
  subscribe?(changed: () => void): () => void;
}

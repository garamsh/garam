// What a page's tasks ask of the app's core, for the organization that
// keeps the page.
import type { TaskSummary } from "../task-pages/model";
import type { TaskPort } from "../task-pages/port";

export interface PageTaskPort extends Pick<
  TaskPort,
  "get" | "people" | "create" | "comment" | "share" | "subscribe"
> {
  // The tasks that link the page and the reader is in. Nothing is said
  // of others (ADR-0475 decision 14).
  ofPage(page: string): Promise<readonly TaskSummary[]>;
}

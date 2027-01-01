// Made-up records for the task screen tests.
import type { TaskDetail, TaskSummary } from "../model";

export const person = (name: string, bot = false) => ({
  id: name,
  name,
  bot,
});

export function task(over: Partial<TaskSummary> = {}): TaskSummary {
  return {
    id: "t",
    title: "Title",
    stage: "doing",
    assignee: person("Sam"),
    requestedBy: person("Sam"),
    changed: "2026-12-28T14:00:00Z",
    moves: [],
    deletes: false,
    ...over,
  };
}

export function detail(over: Partial<TaskDetail> = {}): TaskDetail {
  return {
    ...task(),
    links: [],
    questions: [],
    comments: [],
    redates: false,
    writes: false,
    givable: false,
    ...over,
  };
}

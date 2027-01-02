// How the list is narrowed and ordered. The platform's list takes
// neither, so it is done here over every task.
import { STAGES } from "../cowork/port/model";
import type { TaskSummary } from "./model";

export type Column =
  "stage" | "title" | "assignee" | "requester" | "due" | "changed";

export interface Sort {
  by: Column;
  down: boolean;
}

export interface Narrow {
  search: string;
  stage: string;
  assignee: string;
  requester: string;
  // "org" or "personal": whose the task is.
  kind: string;
}

export const NO_NARROW: Narrow = {
  search: "",
  stage: "",
  assignee: "",
  requester: "",
  kind: "",
};

// Everybody who has a task, the one responsible first.
export const holders = (task: TaskSummary) => [
  task.assignee,
  ...(task.helpers ?? []),
];

export function narrowed(tasks: readonly TaskSummary[], by: Narrow) {
  const needle = by.search.trim().toLowerCase();
  return tasks.filter(
    (task) =>
      [
        task.title,
        ...holders(task).map((one) => one.name),
        task.requestedBy.name,
      ].some((said) => said.toLowerCase().includes(needle)) &&
      (!by.kind || (by.kind === "personal") === !!task.personal) &&
      (!by.stage || task.stage === by.stage) &&
      (!by.assignee || holders(task).some((one) => one.id === by.assignee)) &&
      (!by.requester || task.requestedBy.id === by.requester),
  );
}

// The order the stages are listed in: the reader's turn first.
const ORDER = ["yours", "doing", "waiting", "delivered", "done"];
const place = (stage: string) =>
  ORDER.indexOf(stage) < 0 ? STAGES.length : ORDER.indexOf(stage);

const said: Record<Column, (task: TaskSummary) => string> = {
  stage: (task) => String(place(task.stage)),
  title: (task) => task.title,
  assignee: (task) => task.assignee.name,
  requester: (task) => task.requestedBy.name,
  // A task with no day sorts after those with one.
  due: (task) => task.due ?? "9999",
  changed: (task) => task.changed,
};

// Ties go to what changed last.
export function sorted(tasks: readonly TaskSummary[], sort: Sort) {
  const sign = sort.down ? -1 : 1;
  return [...tasks].sort(
    (a, b) =>
      said[sort.by](a).localeCompare(said[sort.by](b)) * sign ||
      b.changed.localeCompare(a.changed),
  );
}

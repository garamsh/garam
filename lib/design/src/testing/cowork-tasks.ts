import { vi } from "vitest";

import type { TaskEnv } from "../cowork/env/env";
import type {
  Page,
  Party,
  Question,
  Task,
  TaskDraft,
} from "../cowork/port/model";
import { makePage } from "./cowork";

export const me: Party = { id: "me", name: "Me", bot: false };
export const loa: Party = { id: "loa", name: "Loa", bot: true };

export const makeTask = (page: string, over: Partial<Task> = {}): Task => ({
  org: "team",
  orgName: "Team",
  page,
  title: `Task ${page}`,
  status: "doing",
  stage: "doing",
  assignee: loa,
  requestedBy: me,
  last: { id: "m1", move: "assign", by: me, at: 1, status: "planned" },
  questions: 0,
  moves: [],
  ...over,
});

export const makeQuestion = (
  id: string,
  over: Partial<Question> = {},
): Question => ({
  id,
  text: "Ship it now?",
  buttons: [
    { label: "Ship", kind: "primary" },
    { label: "Later", kind: "default" },
  ],
  by: loa,
  at: 1,
  yours: true,
  ...over,
});

// A port of tasks over what the test hands it, each call a mock.
export function taskEnv(
  held: {
    tasks?: Task[];
    questions?: Question[];
    drafts?: TaskDraft[];
    replies?: Record<string, string>;
  } = {},
) {
  const { questions = [], drafts = [], replies = {} } = held;
  const tasks = [...(held.tasks ?? [])];
  const port = {
    listPageTasks: vi.fn(async () => tasks),
    getTask: vi.fn(async (page: string) => {
      const task = tasks.find((x) => x.page === page);
      if (!task)
        throw Object.assign(new Error("not a task"), {
          status: 400,
          code: "cowork.task",
        });
      return task;
    }),
    listQuestions: vi.fn(async () => questions),
    createTask: vi.fn(async (draft: { title: string }) => {
      const task = makeTask("made", { title: draft.title, stage: "delivered" });
      tasks.push(task);
      return task;
    }),
    moveTask: vi.fn(async (page: string) => makeTask(page)),
    answerQuestion: vi.fn(async (page: string) => makeTask(page)),
    withdrawQuestion: vi.fn(async (page: string) => makeTask(page)),
    openTask: vi.fn(),
    readTaskDrafts: vi.fn(async () => drafts),
    keepTaskDraft: vi.fn(async () => {}),
    dropTaskDraft: vi.fn(async () => {}),
    readReply: vi.fn(async (key: string) => replies[key] ?? ""),
    keepReply: vi.fn(async () => {}),
    dropReply: vi.fn(async () => {}),
    listPages: vi.fn(async () => [] as Page[]),
    getPage: vi.fn(async (id: string) =>
      makePage(id, {
        blocks: [{ id: "x", type: "p", text: "How it begins", by: "me" }],
      }),
    ),
  } satisfies TaskEnv["port"];
  const t: TaskEnv["t"] = (word, vars) =>
    vars ? `${word} ${Object.values(vars).join(" ")}` : word;
  return { port, t };
}

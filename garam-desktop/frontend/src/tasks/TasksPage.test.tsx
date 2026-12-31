// @vitest-environment jsdom
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import type * as worktask from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/worktask";
import type { CoworkCore } from "../core/coworkCore";
import type { WorkTaskCalls } from "../core/workTasks";
import type { TaskDetail } from "@garam/design/task-pages/model";
import { taskPort } from "./taskPort";
import { TasksPage } from "./TasksPage";

afterEach(cleanup);

const sam = { id: "grn:user:sam", name: "Sam", bot: false };
const jin = { id: "grn:acme/iam/bot/jin", name: "Jin", bot: true };

const task = (id: string, org: string, over: Partial<worktask.Task> = {}) =>
  ({
    org,
    orgName: org,
    id,
    title: `Task ${id}`,
    status: "todo",
    stage: "doing",
    assignee: jin,
    requestedBy: sam,
    links: [],
    moves: ["finish"],
    writes: true,
    deletes: true,
    version: 4,
    last: {
      id: `move-${id}`,
      move: "assign",
      at: "2026-12-20T09:00:00Z",
      status: "todo",
    },
    ...over,
  }) as unknown as worktask.Task;

const calls = (over: Partial<WorkTaskCalls> = {}) =>
  ({
    list: vi.fn(async (done: boolean) => ({
      tasks: done ? [] : [task("a", "acme"), task("b", "bolt")],
      orgs: [],
      orgsUnread: false,
      moving: false,
      more: false,
    })),
    move: vi.fn(async () => task("a", "acme")),
    give: vi.fn(async () =>
      task("a", "acme", {
        unshared: [
          { link: "grn:acme/iam/document/d", mayShare: true, title: "Plan" },
        ],
      }),
    ),
    share: vi.fn(async () => {}),
    ...over,
  }) as unknown as WorkTaskCalls;

const core = {
  coworkSpace: () => ({ people: async () => [], tree: async () => [] }),
} as unknown as CoworkCore;

test("lists the organization's tasks alone", async () => {
  render(
    <TasksPage
      core={core}
      org="acme"
      name="Acme"
      openPage={() => {}}
      calls={calls()}
    />,
  );

  expect(await screen.findByText("Task a")).toBeTruthy();
  expect(screen.queryByText("Task b")).toBeNull();
});

test("says an organization whose tasks could not be read", async () => {
  const port = taskPort(
    "acme",
    "Acme",
    calls({
      list: vi.fn(async () => ({
        tasks: [],
        orgs: [{ org: "acme", name: "Acme", state: "unavailable" }],
        orgsUnread: false,
      })) as unknown as WorkTaskCalls["list"],
    }),
    async () => [],
  );

  expect((await port.list()).unread).toEqual([
    { id: "acme", name: "Acme", why: "failed" },
  ]);
});

test("moves a task over its last move, and links over its version", async () => {
  const made = calls({
    link: vi.fn(async () =>
      task("a", "acme"),
    ) as unknown as WorkTaskCalls["link"],
  });
  const port = taskPort("acme", "Acme", made, async () => []);
  const [one] = (await port.list()).tasks;

  await port.move(one!, "finish");
  await port.link(one as never, "grn:acme/iam/document/d");

  expect(made.move).toHaveBeenCalledWith("acme", "a", {
    move: "finish",
    to: undefined,
    over: "move-a",
  });
  expect(made.link).toHaveBeenCalledWith(
    "acme",
    "a",
    "grn:acme/iam/document/d",
    4,
  );
});

test("names the pages to ask about to whoever was given the task", async () => {
  const port = taskPort("acme", "Acme", calls(), async () => []);
  const [one] = (await port.list()).tasks;

  expect(await port.give(one as never, "grn:user:bot")).toEqual([
    { link: "grn:acme/iam/document/d", title: "Plan", to: "Jin" },
  ]);
});

test("finishes a task from its row, over its last move", async () => {
  const made = calls();
  render(
    <TasksPage
      core={core}
      org="acme"
      name="Acme"
      openPage={() => {}}
      calls={made}
    />,
  );
  await screen.findByText("Task a");

  fireEvent.keyDown(
    screen.getByRole("button", { name: /More|taskPages\.more/ }),
    { key: "Enter" },
  );
  fireEvent.click(await screen.findByRole("menuitem", { name: /Done/ }));

  await waitFor(() =>
    expect(made.move).toHaveBeenCalledWith("acme", "a", {
      move: "finish",
      to: undefined,
      over: "move-a",
    }),
  );
});

test("shares one page alone when the person says so", async () => {
  const made = calls();
  const port = taskPort("acme", "Acme", made, async () => []);

  await port.give!({ id: "a" } as TaskDetail, "bot-1");
  await port.share!("a", "grn:acme/iam/document/d");

  expect(made.share).toHaveBeenCalledWith(
    "acme",
    "a",
    "grn:acme/iam/document/d",
    jin.id,
  );
});

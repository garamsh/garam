// @vitest-environment jsdom
import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import type * as worktask from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/worktask";
import { SeatBotBlocked, type SeatBotCore } from "../bots/SeatBotBlocked";
import type { CoworkCore } from "../core/coworkCore";
import type { Bot } from "../core/place";
import { TASK_CHANGED } from "../core/tasks";
import type { WorkTaskCalls } from "../core/workTasks";
import type { TaskDetail } from "@garam/design/task-pages/model";
import { AccountsOpener } from "../lib/accountsOpener";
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
  coworkSpace: () => ({ taskPeople: async () => [], tree: async () => [] }),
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
    async () => [],
    "Personal",
  );

  expect((await port.list()).unread).toEqual([
    { id: "acme", name: "Acme", why: "failed" },
  ]);
});

test("says an organization's tasks are being moved, and when to ask again", async () => {
  const port = taskPort(
    "acme",
    "Acme",
    calls({
      list: vi.fn(async () => ({
        tasks: [],
        orgs: [{ org: "acme", name: "Acme", state: "moving", retryAfter: 40 }],
        orgsUnread: false,
      })) as unknown as WorkTaskCalls["list"],
    }),
    async () => [],
    async () => [],
    "Personal",
  );

  expect((await port.list()).unread).toEqual([
    { id: "acme", name: "Acme", why: "moving", retryAfter: 40 },
  ]);
});

test("hands a task back with why, and sets its due over its version", async () => {
  const made = calls({
    setDue: vi.fn(async () =>
      task("a", "acme"),
    ) as unknown as WorkTaskCalls["setDue"],
  });
  const port = taskPort(
    "acme",
    "Acme",
    made,
    async () => [],
    async () => [],
    "Personal",
  );
  const [one] = (await port.list()).tasks;

  await port.setDue(one as never, "2027-01-08");
  await port.move(one!, "return", undefined, "not mine");

  expect(made.setDue).toHaveBeenCalledWith("acme", "a", "2027-01-08", 4);
  expect(made.move).toHaveBeenCalledWith(
    "acme",
    "a",
    expect.objectContaining({ move: "return", note: "not mine" }),
  );
});

test("moves a task over its last move, and links over its version", async () => {
  const made = calls({
    link: vi.fn(async () =>
      task("a", "acme"),
    ) as unknown as WorkTaskCalls["link"],
  });
  const port = taskPort(
    "acme",
    "Acme",
    made,
    async () => [],
    async () => [],
    "Personal",
  );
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

test.each([
  ["an organization's question garam says nothing of", "acme", undefined, true],
  ["one with words from outside", "acme", true, true],
  ["one without", "acme", false, false],
  ["a question of the reader's own task", "", undefined, false],
])("says outside words are in %s", async (_, org, outside, said) => {
  const made = calls({
    task: vi.fn(async () => ({
      task: task("a", org),
      questions: [
        {
          id: "q",
          text: "Which?",
          buttons: [],
          by: jin,
          at: "2026-12-20T09:00:00Z",
          yours: true,
          outside,
        },
      ],
    })) as unknown as WorkTaskCalls["task"],
  });
  const port = taskPort(
    org,
    "Acme",
    made,
    async () => [],
    async () => [],
    "Personal",
  );

  const one = await port.get("a");

  expect(one.questions[0]!.outside).toBe(said);
});

test("names the pages to ask about to whoever was given the task", async () => {
  const port = taskPort(
    "acme",
    "Acme",
    calls(),
    async () => [],
    async () => [],
    "Personal",
  );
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
  const port = taskPort(
    "acme",
    "Acme",
    made,
    async () => [],
    async () => [],
    "Personal",
  );

  await port.give!({ id: "a" } as TaskDetail, "bot-1");
  await port.share!("a", "grn:acme/iam/document/d");

  expect(made.share).toHaveBeenCalledWith(
    "acme",
    "a",
    "grn:acme/iam/document/d",
    jin.id,
  );
});

const owner = { id: "owner", name: "Me", bot: false };
const ownTask = (id: string, over: Partial<worktask.Task> = {}) =>
  task(id, "", {
    title: `Secret ${id}`,
    assignee: owner,
    requestedBy: owner,
    ...over,
  });
const listing = (tasks: worktask.Task[]) =>
  vi.fn(async (done: boolean) => ({
    tasks: done ? [] : tasks,
    orgs: [],
    orgsUnread: false,
    moving: false,
    more: false,
  })) as unknown as WorkTaskCalls["list"];

test("keeps everything of the person's own tasks off the organization", async () => {
  const made = calls({
    list: listing([task("a", "acme"), ownTask("p")]),
    // A task of their own offers nothing an organization's call does,
    // whatever is said of it.
    task: vi.fn(async () => ({
      task: { ...ownTask("p"), writes: true, mayErrand: "yes" },
    })) as unknown as WorkTaskCalls["task"],
    create: vi.fn(async () =>
      ownTask("n"),
    ) as unknown as WorkTaskCalls["create"],
    answer: vi.fn(async () =>
      ownTask("p"),
    ) as unknown as WorkTaskCalls["answer"],
    comment: vi.fn(async () => {}) as unknown as WorkTaskCalls["comment"],
    remove: vi.fn(async () => {}) as unknown as WorkTaskCalls["remove"],
  });
  const people = vi.fn(async () => []);
  const port = taskPort(
    "acme",
    "Acme",
    made,
    people,
    async () => [],
    "Personal",
  );

  // A page opened before the list is read still asks this PC.
  const detail = await port.get("p");
  expect([detail.writes, detail.givable]).toEqual([false, false]);
  await port.move(detail, "finish");
  await port.answer(detail, "q", { words: "Secret words" });
  await port.comment(detail, "Secret comment");
  await port.remove(detail);
  await port.create({
    id: "n",
    title: "Secret new",
    links: [],
    buttons: [],
    personal: true,
  });

  for (const call of [
    made.task,
    made.move,
    made.answer,
    made.comment,
    made.remove,
    made.create,
  ]) {
    expect(call).toHaveBeenCalledTimes(1);
    const [space] = (call as unknown as { mock: { calls: string[][] } }).mock
      .calls[0]!;
    expect(space).toBe("");
  }
});

test("mixes the person's own tasks in, each once over the pages", async () => {
  const many = Array.from({ length: 60 }, (_, at) => {
    const id = String(at).padStart(2, "0");
    return at % 2 ? ownTask(id) : task(id, "acme");
  });
  const list = listing(many);
  const made = calls({ list });
  render(
    <TasksPage
      core={core}
      org="acme"
      name="Acme"
      openPage={() => {}}
      calls={made}
    />,
  );

  const lines = () =>
    [...document.querySelectorAll<HTMLElement>("[data-row]")].map(
      (line) => line.textContent,
    );
  await waitFor(() => expect(lines()).toHaveLength(50));
  const first = lines();
  expect(screen.getAllByText("Personal").length).toBe(25);
  fireEvent.click(screen.getByRole("button", { name: "Next" }));
  const all = [...first, ...lines()];
  expect(all).toHaveLength(60);
  expect(new Set(all).size).toBe(60);

  // Finding is done here: no request carries what is typed.
  const asked = vi.mocked(list).mock.calls.length;
  fireEvent.change(screen.getByRole("searchbox"), {
    target: { value: "Secret 01" },
  });
  await waitFor(() => expect(lines()).toEqual(["Secret 01"]));
  expect(vi.mocked(list).mock.calls.length).toBe(asked);
});

test("shows a person in no organization their own tasks, unmarked", async () => {
  render(
    <TasksPage
      core={core}
      org=""
      name=""
      openPage={() => {}}
      calls={calls({ list: listing([ownTask("p")]) })}
    />,
  );

  expect(await screen.findByText("Secret p")).toBeTruthy();
  expect(screen.queryByText("Personal")).toBeNull();
  expect(screen.queryByRole("button", { name: "Space" })).toBeNull();
});

test("opens the task another screen opened it on", async () => {
  const made = calls({
    task: vi.fn(async () => ({
      task: task("a", "acme"),
      questions: [],
      comments: [],
      previews: [],
    })) as unknown as WorkTaskCalls["task"],
  });
  const seen = vi.fn();
  render(
    <TasksPage
      core={core}
      org="acme"
      name="Acme"
      openPage={() => {}}
      opened="a"
      seen={seen}
      calls={made}
    />,
  );

  await waitFor(() => expect(made.task).toHaveBeenCalledWith("acme", "a"));
  expect(seen).toHaveBeenCalled();
});

test("reads the tasks again by itself while the screen is open", () => {
  vi.useFakeTimers();
  const port = taskPort(
    "acme",
    "Acme",
    calls(),
    async () => [],
    async () => [],
    "Personal",
  );
  const changed = vi.fn();

  const stop = port.subscribe!(changed);
  vi.advanceTimersByTime(15_000);
  stop();
  vi.advanceTimersByTime(15_000);

  expect(changed).toHaveBeenCalledTimes(1);
  vi.useRealTimers();
});

test("draws what the bot doing a task asks, and sends the answer", async () => {
  const bot = { id: "grn:user:iam/bot/rei", name: "Rei", bot: true };
  const given = task("a", "acme", {
    assignee: sam,
    mine: true,
    mayErrand: "yes",
    errand: {
      id: "e",
      bot,
      owner: sam,
      state: "asking",
      question: {
        id: "q",
        kind: "question",
        by: bot,
        at: "2026-12-20T09:00:00Z",
        yours: true,
        text: "Which sheet?",
        buttons: [{ label: "This year's" }],
      },
    },
  } as unknown as Partial<worktask.Task>);
  const answerErrand = vi.fn(async () => ({}));
  const takeBack = vi.fn() as unknown as WorkTaskCalls["takeBack"];
  render(
    <TasksPage
      core={
        {
          ...core,
          tasks: { errandBots: async () => [], answerErrand },
        } as unknown as CoworkCore
      }
      org="acme"
      name="Acme"
      openPage={() => {}}
      opened="a"
      calls={calls({
        list: vi.fn(async (done: boolean) => ({
          tasks: done ? [] : [given],
          orgs: [],
          orgsUnread: false,
        })) as unknown as WorkTaskCalls["list"],
        task: vi.fn(async () => ({
          task: given,
        })) as unknown as WorkTaskCalls["task"],
        takeBack,
      })}
    />,
  );

  expect(await screen.findByText("Which sheet?")).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: "This year's" }));
  await waitFor(() =>
    expect(answerErrand).toHaveBeenCalledWith("e", "q", { button: 0 }),
  );

  fireEvent.keyDown(screen.getByRole("button", { name: "More" }), {
    key: "Enter",
  });
  fireEvent.click(
    await screen.findByRole("menuitem", { name: "Take back from my bot" }),
  );
  await waitFor(() => expect(takeBack).toHaveBeenCalledWith("acme", "a"));
});

test("reads a page's tasks and those named, and is told of this app's changes", async () => {
  const ofPage = vi.fn(async (..._: unknown[]) => [task("a", "acme")]);
  const byIds = vi.fn(async (..._: unknown[]) => null);
  const port = taskPort(
    "acme",
    "Acme",
    calls({ ofPage, byIds } as unknown as Partial<WorkTaskCalls>),
    async () => [],
    async () => [],
    "Personal",
  );

  expect((await port.ofPage("p")).map((one) => one.title)).toEqual(["Task a"]);
  expect(ofPage).toHaveBeenCalledWith("acme", "p");
  expect(await port.byIds(["gone"])).toEqual([]);
  expect(byIds).toHaveBeenCalledWith("acme", ["gone"]);

  const changed = vi.fn();
  const stop = port.subscribe!(changed);
  dispatchEvent(new Event(TASK_CHANGED));
  stop();
  dispatchEvent(new Event(TASK_CHANGED));
  expect(changed).toHaveBeenCalledTimes(1);
});

test("hands on how a bot's start on a task stands", async () => {
  const start = { state: "waiting", reason: "turn" };
  const port = taskPort(
    "acme",
    "Acme",
    calls({
      list: vi.fn(async () => ({
        tasks: [task("a", "acme", { start }), task("b", "acme")],
        orgs: [],
        orgsUnread: false,
        moving: false,
        more: false,
      })) as unknown as WorkTaskCalls["list"],
    }),
    async () => [],
    async () => [],
    "Personal",
  );

  // Both of the lists read, the open and the done, hold the same here.
  const [held, plain] = (await port.list()).tasks;

  expect(held?.start).toEqual(start);
  expect(plain?.start).toBeUndefined();
});

const signedOut = {
  name: "jin-1a2b",
  harness: "claude-code",
  stopped: false,
  stopping: false,
  fault: "",
  activity: { finished: [] },
  available: {
    status: "False",
    reason: "WaitingForWorkspace",
    message: "the place holds no usable account of this engine",
    since: "2026-12-20T09:00:00Z",
  },
} as unknown as Bot;

// A task given to Jin, on a PC that holds these of its organizations'
// bots. What answers is the accounts' opener.
const given = (
  held: { registrations?: object[]; seats?: object[] },
  over: Partial<worktask.Task> = {},
) => {
  const open = vi.fn();
  const one = task("a", "acme", over);
  const seats = {
    registrations: async () => held.registrations ?? [],
    seats: async () => held.seats ?? [],
  } as unknown as SeatBotCore;
  const wait = (org: string, bot: string) => (
    <SeatBotBlocked core={seats} org={org} grn={bot} bots={[signedOut]} />
  );
  render(
    <AccountsOpener.Provider value={open}>
      <TasksPage
        core={core}
        org="acme"
        name="Acme"
        openPage={() => {}}
        opened="a"
        botWait={wait}
        calls={calls({
          list: vi.fn(async (done: boolean) => ({
            tasks: done ? [] : [one],
            orgs: [],
            orgsUnread: false,
          })) as unknown as WorkTaskCalls["list"],
          task: vi.fn(async () => ({
            task: one,
          })) as unknown as WorkTaskCalls["task"],
        })}
      />
    </AccountsOpener.Provider>,
  );
  return open;
};

const needsSignIn = "Sign in to this bot’s AI to get it started.";
const registered = { organization: "acme", slug: "jin", bot: signedOut.name };

test.each([
  ["registration", { registrations: [registered] }, jin.id],
  [
    "seat",
    { seats: [{ ...registered, id: "s1", slug: "" }] },
    "grn:acme/iam/bot/reg-s1",
  ],
])(
  "tells the owner why an organization's bot does not start its task, by its %s",
  async (_, held, id) => {
    const open = given(held, { assignee: { ...jin, id } });

    expect(await screen.findByText(needsSignIn)).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Sign in" }));
    expect(open).toHaveBeenCalledWith("claude-code");
  },
);

test.each([
  ["another's bot", { registrations: [{ ...registered, slug: "rei" }] }, {}],
  [
    "a bot of another organization",
    { registrations: [{ ...registered, organization: "bolt" }] },
    {},
  ],
  [
    "a task that is done",
    { registrations: [registered] },
    { status: "done", stage: "done" } as Partial<worktask.Task>,
  ],
])("says nothing of why for %s", async (_, held, over) => {
  given(held, over);

  expect(await screen.findByRole("heading", { name: "Task a" })).toBeTruthy();
  await act(async () => {});
  expect(screen.queryByText(needsSignIn)).toBeNull();
});

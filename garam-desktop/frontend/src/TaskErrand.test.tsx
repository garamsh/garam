import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import type * as core from "../bindings/github.com/garamsh/garam/garam-desktop/internal/document";
import {
  Kind,
  type Participant,
} from "../bindings/github.com/garamsh/garam/garam-desktop/internal/participant";

import { TaskRows } from "./InboxTasks";
import { TaskErrand } from "./TaskErrand";
import { type TaskCalls, taskCalls } from "./tasks";

vi.stubGlobal(
  "ResizeObserver",
  class {
    observe() {}
    unobserve() {}
    disconnect() {}
  },
);
Element.prototype.scrollIntoView = () => {};
// The menu asks the window's width, which jsdom has none of.
vi.stubGlobal("matchMedia", () => ({
  matches: false,
  addEventListener() {},
  removeEventListener() {},
}));

afterEach(() => {
  cleanup();
  localStorage.clear();
});

const task = (over: Partial<core.Task> = {}) =>
  ({
    org: "acme",
    page: "p",
    last: { id: "m1" },
    mayErrand: "yes",
    ...over,
  }) as core.Task;

const errand = (over: Partial<core.TaskErrand> = {}) =>
  ({
    id: "e1",
    bot: { id: "grn:loa", name: "loa", bot: true },
    owner: { id: "u-1", name: "Sam", bot: false },
    state: "working",
    ...over,
  }) as core.TaskErrand;

// garam knows a personal bot by the id it has on this PC.
const here = [
  { id: "bot-2", name: "나루", kind: Kind.KindBot, harness: "codex" },
] as Participant[];

function show(of: core.Task, over: Partial<TaskCalls> = {}) {
  const calls: TaskCalls = {
    ...taskCalls,
    errandBots: vi.fn(async () => [
      {
        grn: "grn:naru",
        name: "bot-2",
        off: false,
        status: "online",
        pc: "study",
      },
      { grn: "grn:loa", name: "loa", off: false, pc: "study" },
    ]),
    assignErrand: vi.fn(async () => of),
    releaseErrand: vi.fn(async () => {}),
    ...over,
  };
  const changed = vi.fn();
  const view = render(
    <TaskErrand
      calls={calls}
      task={of}
      participants={here}
      buttonAt={document.body}
      newBot={vi.fn()}
      changed={changed}
    />,
  );
  return { calls, changed, ...view };
}

const menu = async () =>
  fireEvent.click(await screen.findByRole("button", { name: /^Give(n)? to/ }));
const rows = () => screen.getAllByRole("option");
// The state line, whose name stands apart in it.
const line = (said: string) =>
  screen.getByText(
    (_, at) => at?.tagName === "SPAN" && at.textContent === said,
  );

// A garam of today gives no errands, so a release shows no button that
// does nothing.
test.each([
  ["says nothing of errands", task({ mayErrand: undefined })],
  [
    "is asked by another than the assignee",
    task({ mayErrand: "not_assignee" }),
  ],
  ["is of the personal Cowork", task({ org: undefined })],
])("draws nothing where the task %s", (_, of) => {
  const { container, calls } = show(of);
  expect(container.childElementCount).toBe(0);
  expect(screen.queryByRole("button")).toBeNull();
  expect(calls.errandBots).not.toHaveBeenCalled();
});

test("gives the task over its last move, and reads it again", async () => {
  const { calls, changed } = show(task());
  await menu();
  // This PC's Codex bot takes no task yet, and stands last.
  expect(rows().map((row) => row.textContent)).toEqual([
    "loastudy",
    "나루Codex bots can’t take this yet",
  ]);
  expect(screen.getByText("study")).toBeTruthy();
  fireEvent.click(rows()[0]);
  await waitFor(() => expect(changed).toHaveBeenCalled());
  expect(calls.assignErrand).toHaveBeenCalledExactlyOnceWith("acme", "p", {
    id: expect.stringMatching(/^[0-9a-f-]{36}$/),
    bot: "grn:loa",
    over: "m1",
    replaces: undefined,
  });
});

test("says what the bot is at, and takes the task back", async () => {
  const { calls, changed } = show(task({ errand: errand() }));
  expect(line("loa is doing it for you")).toBeTruthy();
  await menu();
  fireEvent.click(screen.getByText("Take it back"));
  await waitFor(() => expect(changed).toHaveBeenCalled());
  expect(calls.releaseErrand).toHaveBeenCalledExactlyOnceWith("acme", "p");
});

test("still takes the task back where no more may be given", async () => {
  show(task({ mayErrand: "off", errand: errand() }));
  await menu();
  expect(rows().map((row) => row.textContent)).toEqual([
    "loastudyHas this task",
  ]);
  expect(screen.getByText("Take it back")).toBeTruthy();
});

test("cannot be pressed where the organization does not allow it", async () => {
  show(task({ mayErrand: "forbidden" }));
  const button = await screen.findByRole<HTMLButtonElement>("button");
  expect(button.disabled).toBe(true);
  const said = screen.getByText(
    "You can’t give tasks to your bot in this organization",
  );
  expect(button.getAttribute("aria-describedby")).toBe(said.id);
});

test("says why a press was refused", async () => {
  show(task(), {
    assignErrand: vi.fn(async () => {
      throw new Error("refused", { cause: { code: "cowork.errand_bot_off" } });
    }),
  });
  await menu();
  fireEvent.click(rows()[0]);
  expect((await screen.findByRole("alert")).textContent).toBe(
    "That bot is switched off, so it takes no task.",
  );
});

test("lists the bots picked last first, and replaces the live errand", async () => {
  localStorage.setItem(
    "garam-desktop:errand-picks",
    JSON.stringify(["grn:kai"]),
  );
  const { calls } = show(task({ errand: errand() }), {
    errandBots: vi.fn(async () => [
      { grn: "grn:loa", name: "loa", off: false },
      { grn: "grn:kai", name: "kai", off: false },
    ]),
  });
  await menu();
  await waitFor(() => expect(rows()).toHaveLength(2));
  expect(rows()[0].textContent).toBe("kai");
  fireEvent.click(rows()[0]);
  await waitFor(() =>
    expect(calls.assignErrand).toHaveBeenCalledExactlyOnceWith(
      "acme",
      "p",
      expect.objectContaining({ bot: "grn:kai", replaces: "e1" }),
    ),
  );
});

test("cannot be pressed again while a press is on its way", async () => {
  const assignErrand = vi.fn(() => new Promise<core.Task>(() => {}));
  show(task(), { assignErrand: assignErrand as never });
  await menu();
  fireEvent.click(rows()[0]);
  const button = screen.getByRole<HTMLButtonElement>("button", {
    name: /^Give to/,
  });
  await waitFor(() =>
    expect(button.getAttribute("aria-disabled")).toBe("true"),
  );
  expect(assignErrand).toHaveBeenCalledOnce();
});

test("keeps the button where the bots cannot be read, and reads again", async () => {
  const errandBots = vi
    .fn()
    .mockRejectedValueOnce(new Error("no"))
    .mockRejectedValueOnce(new Error("no"))
    .mockResolvedValue([{ grn: "grn:loa", name: "loa", off: false }]);
  show(task({ errand: errand() }), { errandBots });
  await menu();
  expect((await screen.findByRole("alert")).textContent).toBe(
    "Your bots could not be read.",
  );
  expect(screen.getByText("Take it back")).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: "Read again" }));
  await waitFor(() => expect(screen.queryByRole("alert")).toBeNull());
});

test("keeps another's bot apart from this PC's bot of the same id", () => {
  show(
    task({
      mayErrand: "not_assignee",
      errand: errand({ bot: { id: "grn:x", name: "bot-2", bot: true } }),
    }),
  );
  expect(screen.getByText("bot-2")).toBeTruthy();
  expect(screen.queryByText("나루")).toBeNull();
});

test.each([
  ["waiting", "loa starts when its PC is on"],
  ["asking", "loa has a question"],
  ["stopped", "loa stopped"],
  ["given", "Given to loa"],
  ["something new", "Given to loa"],
])("says of an errand that is %s", (state, said) => {
  show(task({ errand: errand({ state }) }));
  expect(line(said)).toBeTruthy();
});

test("says whose bot it is to who is not its owner", () => {
  show(task({ mayErrand: "not_assignee", errand: errand() }));
  expect(line("Sam’s loa is doing it")).toBeTruthy();
});

test("says so where the task could not be taken back", async () => {
  show(task({ errand: errand() }), {
    releaseErrand: vi.fn(async () => {
      throw new Error("refused");
    }),
  });
  await menu();
  fireEvent.click(screen.getByText("Take it back"));
  expect((await screen.findByRole("alert")).textContent).toBe(
    "That did not go through. Try again.",
  );
});

const listed = (of: core.Task) =>
  render(
    <TaskRows
      participants={here}
      open={vi.fn()}
      tasks={
        {
          open: { data: { tasks: [of], counts: { done: 0 } } },
          done: {},
          doneOpen: false,
          viewers: new Map([["acme", "u-1"]]),
        } as unknown as Parameters<typeof TaskRows>[0]["tasks"]
      }
    />,
  );
const bot2 = { id: "bot-2", name: "bot-2", bot: true };
const mine = errand().owner;
const another = { id: "u-2", name: "Kim", bot: false };

test.each([
  ["a bot of the person's by its name", mine, "working", "나루"],
  ["another's bot by the stage alone", another, "working", undefined],
  ["a newer server's state by the stage", mine, "resting", undefined],
])("tells on a row %s", (_, owner, state, name) => {
  const { container } = listed(
    task({
      stage: "yours" as core.Task["stage"],
      title: "Fees",
      assignee: owner,
      requestedBy: mine,
      errand: errand({ bot: bot2, owner, state: state as "working" }),
    }),
  );
  expect(container.textContent?.includes("나루")).toBe(!!name);
  expect(container.textContent).not.toContain("errand.");
});

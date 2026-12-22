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

const here = [
  { id: "naru", name: "naru", kind: Kind.KindBot, harness: "codex" },
] as Participant[];

function show(of: core.Task, over: Partial<TaskCalls> = {}) {
  const calls: TaskCalls = {
    ...taskCalls,
    errandBots: vi.fn(async () => [
      {
        grn: "grn:naru",
        name: "naru",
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
    "naruCodex bots can’t take this yet",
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
  expect(screen.getByText("loa is doing it for you")).toBeTruthy();
  await menu();
  fireEvent.click(screen.getByText("Take it back"));
  await waitFor(() => expect(changed).toHaveBeenCalled());
  expect(calls.releaseErrand).toHaveBeenCalledExactlyOnceWith("acme", "p");
});

test("still takes the task back where no more may be given", async () => {
  show(task({ mayErrand: "off", errand: errand() }));
  await menu();
  expect(rows().map((row) => row.textContent)).toEqual(["loastudy"]);
  expect(screen.getByText("Take it back")).toBeTruthy();
});

test("cannot be pressed where the organization does not allow it", async () => {
  show(task({ mayErrand: "forbidden" }));
  const button = await screen.findByRole<HTMLButtonElement>("button");
  expect(button.disabled).toBe(true);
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

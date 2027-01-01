import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import {
  type HeldTask,
  TaskScope,
  TaskState,
} from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/bottool";
import { Kind } from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/participant";
import {
  type Registration,
  State as RegistrationState,
} from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/registeredbot";
import { Move } from "../../bindings/github.com/garamsh/garam/lib/cowork";
import type { CoworkCore } from "../core/coworkCore";
import { WaitingAnswer } from "../inbox/WaitingAnswer";
import { stubCore } from "../testing/stubCore";
import { fakeCowork } from "../testing/stubCowork";
import { TASK_WAIT } from "../core/tasks";

afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

const held = (over: Partial<HeldTask> = {}): HeldTask => ({
  id: "h1",
  bot: "ada",
  organization: false,
  to: "kim",
  move: Move.MoveAssign,
  page: "",
  title: "Send the report",
  body: "<b>Numbers</b> by Friday",
  due: "",
  parent: "",
  question: null,
  scope: TaskScope.ScopeRecipient,
  state: TaskState.TaskHeld,
  heldAt: "2026-12-22T09:00:00Z",
  ...over,
});

const participants = async () =>
  [
    { id: "ada", name: "Ada", kind: Kind.KindBot },
    { id: "kim", name: "Kim", kind: Kind.KindBot },
  ] as never;

const show = async (
  over: Parameters<typeof stubCore>[0],
  props: Partial<Parameters<typeof WaitingAnswer>[0]> = {},
) => {
  render(
    <WaitingAnswer
      core={stubCore({ participants, ...over })}
      held={{ source: "held_task", id: "h1" }}
      answered={() => {}}
      {...props}
    />,
  );
  await screen.findByRole("heading", { name: /wants to give/ });
};

const press = (name: string) =>
  fireEvent.click(screen.getByRole("button", { name }));
const queryButton = (name: string) => screen.queryByRole("button", { name });

test("shows what a bot wants to give, as text, and approves it once or for good", async () => {
  const approveTask = vi.fn(async () => {});
  await show({ heldTasks: async () => [held()], approveTask });

  expect(screen.getByText("Send the report")).toBeTruthy();
  expect(screen.getByText("<b>Numbers</b> by Friday")).toBeTruthy();

  await act(async () => press("Approve"));
  await act(async () => press("Always allow to Kim"));

  expect(approveTask.mock.calls).toEqual([
    ["h1", false],
    ["h1", true],
  ]);
});

test("says an organization's approval for good covers anyone in it, to a member by name", async () => {
  const cowork: CoworkCore = {
    coworkSpace: () => ({
      ...fakeCowork([]),
      taskPeople: async () => [
        { id: "grn:user:lee", name: "Lee", bot: false, you: false },
      ],
    }),
  };
  await show(
    {
      heldTasks: async () => [
        held({
          organization: true,
          to: "grn:user:lee",
          scope: TaskScope.ScopeOrganization,
        }),
      ],
    },
    {
      cowork,
      registrations: async () => [
        {
          bot: "ada",
          organization: "acme",
          state: RegistrationState.StateActive,
        } as Registration,
      ],
    },
  );

  expect(
    screen.getByRole("button", {
      name: "Always allow to anyone in this organization",
    }),
  ).toBeTruthy();
  expect(
    await screen.findByRole("heading", { name: /give Lee a task/ }),
  ).toBeTruthy();
});

test("offers nothing on a task being done, and only deleting one that may have been", async () => {
  await show({
    heldTasks: async () => [held({ state: TaskState.TaskRunning })],
  });
  expect(screen.getByText("Being done now.")).toBeTruthy();
  expect(queryButton("Approve")).toBeNull();
  expect(queryButton("Delete")).toBeNull();
  cleanup();

  const refuseTask = vi.fn(async () => {});
  await show({
    heldTasks: async () => [held({ state: TaskState.TaskUnknown })],
    refuseTask,
  });
  expect(screen.getByText(/isn’t known whether this was made/)).toBeTruthy();
  expect(queryButton("Approve")).toBeNull();
  await act(async () => press("Delete"));
  expect(refuseTask).toHaveBeenCalledWith("h1");
});

test.each([
  ["held_task.moved", /has changed since the bot wrote this/],
  ["held_task.no_page", /gone or in the trash/],
  ["held_task.unsure", /isn’t known whether this was sent/],
  ["held_task.refused", /Cowork doesn’t take this/],
])("keeps saying %s after the task has left the list", async (code, words) => {
  let waiting = [held()];
  await show({
    heldTasks: async () => waiting,
    approveTask: async () => {
      waiting = [];
      throw new Error("no", { cause: { code } });
    },
  });

  await act(async () => press("Approve"));

  const said = await screen.findByText(words);
  expect(said.textContent).toContain("Send the report");
  expect(queryButton("Approve")).toBeNull();
});

test("takes one press while a decision is out, also on the task opened again", async () => {
  let answer = () => {};
  const approveTask = vi.fn(
    () => new Promise<void>((resolve) => (answer = resolve)),
  );
  await show({ heldTasks: async () => [held()], approveTask });

  press("Approve");
  press("Approve");
  cleanup();
  await show({ heldTasks: async () => [held()], approveTask });
  press("Approve");

  expect(approveTask).toHaveBeenCalledTimes(1);
  await act(async () => answer());
});

test("cancels a decision that gets no answer and says it may have been done", async () => {
  const cancel = vi.fn();
  await show({
    heldTasks: async () => [held()],
    approveTask: () => Object.assign(new Promise<void>(() => {}), { cancel }),
  });

  vi.useFakeTimers({ shouldAdvanceTime: true });
  press("Approve");
  await act(() => vi.advanceTimersByTimeAsync(TASK_WAIT + 100));

  expect(screen.getByText(/It may have been done/)).toBeTruthy();
  expect(cancel).toHaveBeenCalled();
  expect(
    (screen.getByRole("button", { name: "Approve" }) as HTMLButtonElement)
      .disabled,
  ).toBe(false);
});

test("approves nothing for a member not named, and reads the members again", async () => {
  let reads = 0;
  const cowork: CoworkCore = {
    coworkSpace: () => ({
      ...fakeCowork([]),
      taskPeople: async () => {
        if (++reads === 1) throw new Error("offline");
        return [{ id: "grn:user:lee", name: "Lee", bot: false, you: false }];
      },
    }),
  };
  await show(
    {
      heldTasks: async () => [held({ organization: true, to: "grn:user:lee" })],
    },
    {
      cowork,
      registrations: async () => [
        {
          bot: "ada",
          organization: "acme",
          state: RegistrationState.StateActive,
        } as Registration,
      ],
    },
  );

  const approve = () =>
    screen.getByRole("button", { name: "Approve" }) as HTMLButtonElement;
  expect(screen.queryByText(/grn:user:lee/)).toBeNull();
  expect(screen.getByText(/can’t be approved yet/)).toBeTruthy();
  expect(approve().disabled).toBe(true);

  expect(
    await screen.findByRole(
      "heading",
      { name: /give Lee a task/ },
      { timeout: 4000 },
    ),
  ).toBeTruthy();
  expect(approve().disabled).toBe(false);
});

test("says a task was sent where only always allowing was not saved", async () => {
  await show({
    heldTasks: async () => [held()],
    approveTask: async () => {
      throw new Error("no", { cause: { code: "held_task.not_allowed" } });
    },
  });

  await act(async () => press("Always allow to Kim"));

  expect(
    await screen.findByText(/was sent, but “always allow” couldn’t be saved/),
  ).toBeTruthy();
  expect(screen.queryByText(/Couldn’t approve/)).toBeNull();
});

// An organization's held task for Lee, whose members are what people
// answers.
const forLee = (people: () => Promise<unknown>) =>
  show(
    {
      heldTasks: async () => [held({ organization: true, to: "grn:user:lee" })],
    },
    {
      cowork: {
        coworkSpace: () => ({ ...fakeCowork([]), taskPeople: people as never }),
      },
      registrations: async () => [
        {
          bot: "ada",
          organization: "acme",
          state: RegistrationState.StateActive,
        } as Registration,
      ],
    },
  );

const after = (ms: number) => act(() => vi.advanceTimersByTimeAsync(ms));

test("waits twice as long after each read unanswered, up to a minute", async () => {
  vi.useFakeTimers({ shouldAdvanceTime: true });
  const people = vi.fn(async () => {
    throw new Error("offline");
  });
  await forLee(people);

  // Reads at 0, 2, 6, 14 and 30 seconds.
  await after(40_000);
  expect(people).toHaveBeenCalledTimes(5);
  // Then 62, 122 and 182.
  await after(150_000);
  expect(people).toHaveBeenCalledTimes(8);
});

test("says one has left, approves nothing for them, and reads once a minute", async () => {
  vi.useFakeTimers({ shouldAdvanceTime: true });
  const people = vi.fn(async () => []);
  await forLee(people);

  expect(
    await screen.findByText("This person is no longer in the organization."),
  ).toBeTruthy();
  const disabled = (name: string) =>
    (screen.getByRole("button", { name }) as HTMLButtonElement).disabled;
  expect(disabled("Approve")).toBe(true);
  expect(disabled("Refuse")).toBe(false);
  await after(50_000);
  expect(people).toHaveBeenCalledTimes(1);
  await after(20_000);
  expect(people).toHaveBeenCalledTimes(2);
});

test("approves nothing for one named before who has since left", async () => {
  vi.useFakeTimers({ shouldAdvanceTime: true });
  const lee = held({ organization: true, to: "grn:user:lee" });
  let waiting = [lee];
  let members = [{ id: "grn:user:lee", name: "Lee", bot: false, you: false }];
  await show(
    { heldTasks: async () => waiting },
    {
      cowork: {
        coworkSpace: () => ({
          ...fakeCowork([]),
          taskPeople: async () => members,
        }),
      },
      registrations: async () => [
        {
          bot: "ada",
          organization: "acme",
          state: RegistrationState.StateActive,
        } as Registration,
      ],
    },
  );
  await screen.findByRole("heading", { name: /give Lee a task/ });

  // Another task has the members read again.
  members = [];
  waiting = [lee, { ...lee, id: "h2", to: "grn:user:kim" }];
  await after(3_000);

  expect(
    screen.getByText("This person is no longer in the organization."),
  ).toBeTruthy();
  expect(
    (screen.getByRole("button", { name: "Approve" }) as HTMLButtonElement)
      .disabled,
  ).toBe(true);
});

test("shows every page it links before it is approved", async () => {
  await show({
    heldTasks: async () => [
      held({ links: ["p1", "p2"], linkTitles: ["Budget", "p2"] }),
    ],
  });

  expect(screen.getByText("Linked page: Budget")).toBeTruthy();
  expect(screen.getByText("Linked page: p2")).toBeTruthy();
});

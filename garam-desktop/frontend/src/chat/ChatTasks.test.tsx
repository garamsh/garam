import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, expect, test, vi } from "vitest";

import type * as worktask from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/worktask";
import { ChatTasks, type ChatTasksProps } from "./ChatTasks";
import type { CoworkCore } from "../core/coworkCore";
import type { Entry } from "../core/hub";
import { fakeCowork } from "../testing/stubCowork";
import { type WorkTaskCalls, workTaskCalls } from "../core/workTasks";
import { Transcript } from "./Transcript";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

// jsdom lays nothing out, so a test says what is on the screen: all of
// it unless it says otherwise.
let inSight = true;
const watching = new Set<() => void>();
const scroll = (on: boolean) => {
  inSight = on;
  act(() => watching.forEach((tell) => tell()));
};

beforeEach(() => {
  inSight = true;
  watching.clear();
  vi.stubGlobal(
    "IntersectionObserver",
    class {
      tell: () => void;
      constructor(seen: (entries: { isIntersecting: boolean }[]) => void) {
        this.tell = () => seen([{ isIntersecting: inSight }]);
      }
      observe() {
        watching.add(this.tell);
        this.tell();
      }
      disconnect() {
        watching.delete(this.tell);
      }
    },
  );
  vi.stubGlobal(
    "ResizeObserver",
    class {
      observe() {}
      disconnect() {}
    },
  );
  // The window asks whether this is a phone; jsdom cannot say.
  vi.stubGlobal("matchMedia", () => ({
    matches: false,
    addEventListener: () => {},
    removeEventListener: () => {},
  }));
});

const entry = {
  id: "m7",
  sender: "ada",
  recipient: "owner",
  body: "Ship the notes\nby Friday",
  at: "2026-12-22T09:00:00Z",
  failed: false,
} as unknown as Entry;

const made = (over: Partial<worktask.Task> = {}) =>
  ({
    org: "",
    id: "t1",
    title: "Ship the notes",
    stage: "yours",
    assignee: { id: "u1", name: "Sam", bot: false },
    origin: "chat/m7",
    last: { id: "m1", at: "2026-12-22T09:00:00Z" },
    ...over,
  }) as unknown as worktask.Task;

const detail = (over: Partial<worktask.Task> = {}) =>
  ({ task: made(over) }) as unknown as worktask.Detail;

const opened = vi.fn();

const show = (
  space: string,
  over: Partial<WorkTaskCalls> = {},
  unsent: Partial<ChatTasksProps["unsent"]> = {},
  pages = {},
) => {
  const calls = {
    ...workTaskCalls,
    fromChat: async () => [],
    task: async () => detail(),
    ...over,
  } as unknown as WorkTaskCalls;
  const named = async () => [
    { id: "u2", name: "Ada", bot: false, you: false },
    { id: "u1", name: "Sam", bot: false, you: true },
  ];
  const cowork: CoworkCore = {
    coworkSpace: () => ({
      ...fakeCowork([]),
      people: named,
      taskPeople: named,
      ...pages,
    }),
  };
  render(
    <ChatTasks
      chat={{
        cowork,
        calls,
        unsent: {
          cards: async () => ({}),
          keepCard: async () => {},
          ...unsent,
        } as ChatTasksProps["unsent"],
        space,
        orgName: space && "Acme",
        openTask: opened,
      }}
    >
      {(of) => (
        <Transcript
          entries={[entry]}
          left="ada"
          names={(id) => id}
          tasks={of}
        />
      )}
    </ChatTasks>,
  );
};

const makeFromMessage = async () => {
  await userEvent.click(
    await screen.findByRole("button", { name: "Message actions" }),
  );
  await userEvent.click(
    await screen.findByRole("menuitem", { name: "Create task" }),
  );
};

// A task is made once the window knows whom it may be given to.
const create = async () => {
  await waitFor(() =>
    expect(screen.getByRole("dialog").textContent).toContain("Sam"),
  );
  fireEvent.click(await screen.findByRole("button", { name: "Create" }));
};

const card = (name: RegExp) => screen.findByRole("button", { name });

test.each([
  ["the person's own", ""],
  ["an organization's", "acme"],
])(
  "makes %s task of a message, named as its origin and the person's",
  async (_, space) => {
    const make = vi.fn(async (..._: unknown[]) => made({ org: space }));
    const keepCard = vi.fn(async () => {});
    show(
      space,
      { create: make as unknown as WorkTaskCalls["create"] },
      { keepCard: keepCard as never },
    );

    await makeFromMessage();
    await create();

    await waitFor(() =>
      expect(make).toHaveBeenCalledWith(
        space,
        expect.objectContaining({
          title: "Ship the notes",
          text: "Ship the notes\nby Friday",
          assignee: "u1",
          origin: "chat/m7",
        }),
      ),
    );
    expect(
      await card(/Ship the notes.*Your turn.*Assigned to Sam/),
    ).toBeDefined();
    // This PC keeps the cards of an organization's alone.
    expect(keepCard.mock.calls).toEqual(space ? [["acme", "m7", "t1"]] : []);
  },
);

test("keeps what was written when the window is cancelled out of", async () => {
  const make = vi.fn(async () => {
    throw new Error("no");
  });
  show("", { create: make as unknown as WorkTaskCalls["create"] });

  await makeFromMessage();
  await create();

  await screen.findByText("no");
  expect(screen.getByDisplayValue("Ship the notes")).toBeDefined();
});

test("draws the personal tasks made from a message before and opens one", async () => {
  opened.mockClear();
  show("", {
    fromChat: (async () => [made()]) as unknown as WorkTaskCalls["fromChat"],
    task: (async () =>
      detail({ stage: "done" })) as unknown as WorkTaskCalls["task"],
  });

  fireEvent.click(await card(/Ship the notes.*Done/));

  expect(opened).toHaveBeenCalledWith("", "t1");
});

test("draws the card an organization's chat kept, read from the task", async () => {
  const task = vi.fn(async () => detail({ org: "acme", stage: "done" }));
  show(
    "acme",
    { task: task as unknown as WorkTaskCalls["task"] },
    { cards: (async () => ({ m7: ["t1"] })) as never },
  );

  expect(await card(/Ship the notes.*Done/)).toBeDefined();
  expect(task).toHaveBeenCalledWith("acme", "t1");
});

const refusal = (status: number) => new Error("no", { cause: { status } });

const kept = { cards: (async () => ({ m7: ["t1"] })) as never };

test.each([403, 404])(
  "shows no title of a kept card answered %i",
  async (status) => {
    show(
      "acme",
      {
        task: (async () => {
          throw refusal(status);
        }) as unknown as WorkTaskCalls["task"],
      },
      kept,
    );

    expect(await card(/^A task you may not open$/)).toBeDefined();
  },
);

test("says a card could not be read where the read fails otherwise", async () => {
  show(
    "acme",
    {
      task: (async () => {
        throw refusal(503);
      }) as unknown as WorkTaskCalls["task"],
    },
    kept,
  );

  expect(await card(/^The task could not be read\.$/)).toBeDefined();
});

test("reads a kept card only while it is on the screen", async () => {
  inSight = false;
  const task = vi.fn(async () => detail({ org: "acme" }));
  show("acme", { task: task as unknown as WorkTaskCalls["task"] }, kept);

  await screen.findByRole("button", { name: "…" });
  expect(task).not.toHaveBeenCalled();

  scroll(true);

  expect(await card(/Ship the notes/)).toBeDefined();
});

const lockedPages = {
  notices: async () => ({ locked: "cowork.locked", damaged: "" }),
};

test("asks for the keyring where the person's own tasks are locked", async () => {
  show("", {}, {}, { pages: lockedPages });

  expect(
    await screen.findByText("Unlock this PC's keyring to use your Cowork."),
  ).toBeDefined();
});

test("says nothing of the person's keyring in an organization's chat", async () => {
  const cards = vi.fn(async () => ({}));
  show("acme", {}, { cards: cards as never }, { pages: lockedPages });

  await waitFor(() => expect(cards).toHaveBeenCalled());
  await screen.findByRole("button", { name: "Message actions" });
  expect(screen.queryByRole("status")).toBeNull();
});

test("reads the people once for a space's cards, and none without a card", async () => {
  const people = vi.fn(async () => [
    { id: "u1", name: "Sam", bot: false, you: true },
  ]);
  show("", {}, {}, { taskPeople: people });
  await screen.findByRole("button", { name: "Message actions" });
  expect(people).not.toHaveBeenCalled();
  cleanup();

  const two = async () =>
    ["t1", "t2"].map((id) => made({ id })) as worktask.Task[];
  show(
    "",
    { fromChat: two as unknown as WorkTaskCalls["fromChat"] },
    {},
    { taskPeople: people },
  );
  expect(
    await screen.findAllByRole("button", { name: /Ship the notes/ }),
  ).toHaveLength(2);
  expect(people).toHaveBeenCalledTimes(1);
});

import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, expect, test, vi } from "vitest";

import type * as document from "../bindings/github.com/garamsh/garam/garam-desktop/internal/document";
import { ChatTasks } from "./ChatTasks";
import { type CoworkCore, NodeType } from "./cowork";
import type { Entry } from "./hub";
import { coworkNode, fakeCowork } from "./stubCowork";
import { type TaskCalls, taskCalls } from "./tasks";
import { Transcript } from "./Transcript";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

beforeEach(() => {
  vi.stubGlobal(
    "ResizeObserver",
    class {
      observe() {}
      disconnect() {}
    },
  );
  // The small window asks whether this is a phone; jsdom cannot say.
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

const made = (over: object = {}) =>
  ({
    page: "t1",
    title: "Ship the notes",
    status: "todo",
    stage: "yours",
    assignee: { id: "u1", name: "Sam", bot: false },
    requestedBy: { id: "u1", name: "Sam", bot: false },
    last: {
      id: "m1",
      move: "assign",
      by: { id: "u1", name: "Sam", bot: false },
      at: "2026-12-22T09:00:00Z",
    },
    questions: 0,
    moves: [],
    origin: "chat/m7",
    ...over,
  }) as unknown as document.Task;

const show = (
  space: string,
  over: Partial<TaskCalls>,
  comments?: CoworkCore["comments"],
  nodes: Parameters<typeof fakeCowork>[0] = [],
) => {
  const calls: TaskCalls = {
    ...taskCalls,
    fromChat: async () => [],
    drafts: async () => [],
    keepDraft: async () => {},
    dropDraft: async () => {},
    ...over,
  };
  const cowork: CoworkCore = {
    coworkSpace: () => ({
      ...fakeCowork(nodes),
      people: async () => [{ id: "u1", name: "Sam", bot: false, you: true }],
    }),
    tasks: calls,
    comments,
  };
  render(
    <ChatTasks
      chat={{ cowork, calls, space, account: "u1", openLink: () => {} }}
      other="ada"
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
    await screen.findByRole("menuitem", { name: "Make a task" }),
  );
};

test("makes a personal task from a message, naming the message as its origin", async () => {
  const create = vi.fn(async () => made());
  const keepDraft = vi.fn(async () => {});
  show("", { create, keepDraft });

  await makeFromMessage();
  fireEvent.click(await screen.findByRole("button", { name: "Send" }));

  await waitFor(() =>
    expect(create).toHaveBeenCalledWith(
      "",
      expect.objectContaining({
        title: "Ship the notes",
        body: "Ship the notes\nby Friday",
        origin: "chat/m7",
        parent: "",
      }),
    ),
  );
  expect(keepDraft).toHaveBeenCalled();
  expect(
    await screen.findByRole("button", { name: /Ship the notes.*Your turn/ }),
  ).toBeDefined();
});

test("gives an organization's task no origin and still draws its card", async () => {
  const create = vi.fn(async (..._: Parameters<TaskCalls["create"]>) =>
    made({ origin: "" }),
  );
  show("acme", { create });

  await makeFromMessage();
  fireEvent.click(await screen.findByRole("button", { name: "Send" }));

  expect(
    await screen.findByRole("button", { name: /Ship the notes.*Your turn/ }),
  ).toBeDefined();
  expect(create.mock.calls[0][1].origin).toBe("");
});

test("draws the personal tasks made from a message before", async () => {
  show("", { fromChat: async () => [made({ stage: "done" })] });

  expect(
    await screen.findByRole("button", { name: /Ship the notes.*Done/ }),
  ).toBeDefined();
});

test("keeps what was written when the task is refused", async () => {
  const create = vi.fn(async () => {
    throw new Error("no");
  });
  show("", { create });

  await makeFromMessage();
  fireEvent.click(await screen.findByRole("button", { name: "Send" }));

  await waitFor(() => expect(create).toHaveBeenCalled());
  expect(screen.getByDisplayValue("Ship the notes")).toBeDefined();
});

test("a task's window takes a reply where the core keeps comments", async () => {
  show(
    "",
    {
      fromChat: async () => [made({ page: "n-Notes" })],
      task: async () => made({ page: "n-Notes" }),
      pageTasks: async () => [],
      questions: async () => [],
      reply: async () => "",
      keepReply: async () => {},
      dropReply: async () => {},
    },
    {
      list: async () =>
        ({ threads: [], comments: [], version: 1, revision: 0 }) as never,
      add: vi.fn(),
      change: vi.fn(),
      remove: vi.fn(),
      setAside: vi.fn(),
    },
    [coworkNode("Notes", NodeType.NodePage)],
  );

  await userEvent.click(
    await screen.findByRole("button", { name: /Ship the notes.*Your turn/ }),
  );

  expect(
    await screen.findByRole("textbox", { name: /comment|reply/i }),
  ).toBeDefined();
});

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

import type * as document from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/document";
import { ChatTasks } from "./ChatTasks";
import type { CoworkCore } from "../core/coworkCore";
import type { Entry } from "../core/hub";
import { fakeCowork } from "../testing/stubCowork";
import { TASK_WAIT, type TaskCalls, taskCalls } from "../core/tasks";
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
  pages = {},
  comments?: CoworkCore["comments"],
) => {
  const calls: TaskCalls = {
    ...taskCalls,
    fromChat: async () => [],
    drafts: async () => [],
    keepDraft: async () => {},
    dropDraft: async () => {},
    cards: async () => ({}),
    keepCard: async () => {},
    ...over,
  };
  const cowork: CoworkCore = {
    coworkSpace: () => ({
      ...fakeCowork([]),
      people: async () => [{ id: "u1", name: "Sam", bot: false, you: true }],
      ...pages,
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
    await screen.findByRole("menuitem", { name: "Create task" }),
  );
};

test("makes a personal task from a message, naming the message as its origin", async () => {
  const create = vi.fn(async () => made());
  const keepDraft = vi.fn(async () => {});
  show("", { create, keepDraft });

  await makeFromMessage();
  fireEvent.click(await screen.findByRole("button", { name: "Create" }));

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
    await screen.findByRole("button", {
      name: /Ship the notes.*Your turn.*Assigned to/,
    }),
  ).toBeDefined();
});

test("gives an organization's task no origin and still draws its card", async () => {
  const create = vi.fn(async (..._: Parameters<TaskCalls["create"]>) =>
    made({ origin: "" }),
  );
  show("acme", { create });

  await makeFromMessage();
  fireEvent.click(await screen.findByRole("button", { name: "Create" }));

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
  fireEvent.click(await screen.findByRole("button", { name: "Create" }));

  await waitFor(() => expect(create).toHaveBeenCalled());
  expect(screen.getByDisplayValue("Ship the notes")).toBeDefined();
});

const page = {
  id: "t1",
  kind: "page",
  version: 1,
  parent: "",
  title: "Ship the notes",
  body: "",
  order: 1,
  editor: "u1",
  changedAt: "2026-12-22T09:00:00Z",
};

const spacePages = (get: () => Promise<unknown>) => ({
  pages: { ...fakeCowork([]).pages, get },
});

const openCard = async () =>
  fireEvent.click(
    await screen.findByRole("button", { name: /Ship the notes.*Your turn/ }),
  );

test("reads the task once as its window opens", async () => {
  const task = vi.fn(async () => made());
  show(
    "",
    { fromChat: async () => [made()], task, questions: async () => [] },
    spacePages(async () => page),
  );

  await openCard();
  await screen.findByRole("button", { name: "Open as page" });
  await new Promise((done) => setTimeout(done, 200));

  expect(task).toHaveBeenCalledTimes(1);
});

test("says the task could not be read where its page gets no answer", async () => {
  vi.useFakeTimers({ shouldAdvanceTime: true });
  try {
    show(
      "",
      {
        fromChat: async () => [made()],
        task: async () => made(),
        questions: async () => [],
      },
      spacePages(() => new Promise(() => {})),
    );

    await openCard();
    await vi.advanceTimersByTimeAsync(TASK_WAIT + 100);

    expect(
      await screen.findByRole("button", { name: "Try again" }),
    ).toBeDefined();
  } finally {
    vi.useRealTimers();
  }
});

test("draws the card an organization's chat kept, read from the task", async () => {
  const task = vi.fn(async () => made({ org: "acme", stage: "done" }));
  show("acme", { cards: async () => ({ m7: ["t1"] }), task });

  expect(
    await screen.findByRole("button", { name: /Ship the notes.*Done/ }),
  ).toBeDefined();
  expect(task).toHaveBeenCalledWith("acme", "t1");
});

test("keeps the message and the page of an organization's task, not its title", async () => {
  const keepCard = vi.fn(async () => {});
  show("acme", { create: async () => made({ origin: "" }), keepCard });

  await makeFromMessage();
  fireEvent.click(await screen.findByRole("button", { name: "Create" }));

  await waitFor(() =>
    expect(keepCard).toHaveBeenCalledWith("acme", "m7", "t1"),
  );
});

test.each([403, 404])(
  "shows no title of a kept card answered %i",
  async (status) => {
    show("acme", {
      cards: async () => ({ m7: ["t1"] }),
      task: async () => {
        throw new Error("no", { cause: { status } });
      },
    });

    expect(
      await screen.findByRole("button", { name: "A task you may not open" }),
    ).toBeDefined();
  },
);

test("a task's window takes a reply where the core keeps comments", async () => {
  show(
    "",
    {
      fromChat: async () => [made()],
      task: async () => made(),
      pageTasks: async () => [],
      questions: async () => [],
      reply: async () => "",
      keepReply: async () => {},
      dropReply: async () => {},
    },
    // The reply box is for someone who may comment on the task's page.
    spacePages(async () => ({ ...page, role: "edit" })),
    {
      list: async () =>
        ({ threads: [], comments: [], version: 1, revision: 0 }) as never,
      add: vi.fn(),
      change: vi.fn(),
      remove: vi.fn(),
      setAside: vi.fn(),
    },
  );

  await openCard();

  expect(
    await screen.findByRole("textbox", { name: /comment|reply/i }),
  ).toBeDefined();
});

const refusal = (status: number) => new Error("no", { cause: { status } });

test("reads a kept card only while it is on the screen", async () => {
  inSight = false;
  const task = vi.fn(async () => made({ org: "acme" }));
  show("acme", { cards: async () => ({ m7: ["t1"] }), task });

  await screen.findByRole("button", { name: "…" });
  expect(task).not.toHaveBeenCalled();

  scroll(true);

  expect(
    await screen.findByRole("button", { name: /Ship the notes/ }),
  ).toBeDefined();
});

test("reads again a card that could not be read, with no window", async () => {
  const task = vi
    .fn(async () => made({ org: "acme" }))
    .mockRejectedValueOnce(refusal(500));
  show("acme", { cards: async () => ({ m7: ["t1"] }), task });

  await screen.findByRole("button", { name: "The task could not be read." });

  expect(
    await screen.findByRole(
      "button",
      { name: /Ship the notes/ },
      { timeout: 4000 },
    ),
  ).toBeDefined();
});

test("takes the title off a card made here once it may not be opened", async () => {
  let shut = false;
  show("acme", {
    create: async () => made({ origin: "" }),
    task: async () => {
      if (shut) throw refusal(403);
      return made({ org: "acme", origin: "" });
    },
  });
  await makeFromMessage();
  fireEvent.click(await screen.findByRole("button", { name: "Create" }));
  await screen.findByRole("button", { name: /Ship the notes.*Your turn/ });

  shut = true;

  expect(
    await screen.findByRole(
      "button",
      { name: "A task you may not open" },
      { timeout: 4000 },
    ),
  ).toBeDefined();
});

const lockedPages = {
  notices: async () => ({ locked: "cowork.locked", damaged: "" }),
};
const sealed = async (): Promise<never> => {
  throw new Error("locked");
};

test("asks for the keyring where the personal Cowork is locked", async () => {
  show("", { drafts: sealed }, { pages: lockedPages });

  expect(
    await screen.findByText("Unlock this PC's keyring to use your Cowork."),
  ).toBeDefined();
  expect(screen.queryByText("The task could not be read.")).toBeNull();
});

test("says nothing of the person's keyring in an organization's chat", async () => {
  const drafts = vi.fn(sealed);
  const cards = vi.fn(sealed);
  show("acme", { drafts, cards }, { pages: lockedPages });

  await waitFor(() => expect(drafts).toHaveBeenCalled());
  await waitFor(() => expect(cards).toHaveBeenCalled());
  await screen.findByRole("button", { name: "Message actions" });
  expect(screen.queryByRole("status")).toBeNull();
});

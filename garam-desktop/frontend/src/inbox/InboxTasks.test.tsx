import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import type * as document from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/document";
import { type CoworkCore, NodeType } from "../core/coworkCore";
import { Inbox } from "./Inbox";
import { stubCore } from "../testing/stubCore";
import { coworkNode, fakeCowork } from "../testing/stubCowork";
import { TASK_WAIT, type TaskCalls, taskCalls } from "../core/tasks";

afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

// The menu that gives a task to a bot asks the window's width, which
// jsdom has none of.
vi.stubGlobal("matchMedia", () => ({
  matches: false,
  addEventListener() {},
  removeEventListener() {},
}));

const bot = { id: "ada", name: "Ada", bot: true };
const me = { id: "owner", name: "Sam", bot: false };

const task = (over: Partial<document.Task>) =>
  ({
    page: "p",
    title: "Pick a day",
    status: "todo",
    stage: "yours",
    assignee: me,
    requestedBy: bot,
    last: { id: "m1", move: "assign", by: bot, at: "2026-12-22T09:00:00Z" },
    questions: 1,
    moves: [],
    ...over,
  }) as unknown as document.Task;

const question = (over: object = {}) =>
  ({
    id: "q1",
    text: "Which day?",
    buttons: [{ label: "Friday", kind: "default" }],
    by: bot,
    at: "2026-12-22T09:00:00Z",
    yours: true,
    ...over,
  }) as unknown as document.TaskQuestion;

const counts = { yours: 1, delivered: 0, doing: 0, waiting: 0, done: 0 };

const calls = (over: Partial<TaskCalls>): TaskCalls => ({
  ...taskCalls,
  inbox: async () => ({ tasks: [task({})], counts, orgsUnread: false }),
  done: async () => ({ tasks: [], counts, orgsUnread: false }),
  notices: async () => ({ notices: [], orgsUnread: false }),
  questions: async () => [question()],
  reply: async () => "",
  keepReply: async () => {},
  dropReply: async () => {},
  ...over,
});

const show = (
  over: Partial<TaskCalls>,
  openCowork: (space: string, page: string) => void = () => {},
  space = fakeCowork([coworkNode("Plan", NodeType.NodePage)]),
  comments?: CoworkCore["comments"],
) => {
  const cowork: CoworkCore = {
    coworkSpace: () => space,
    tasks: calls(over),
    comments,
  };
  return render(
    <Inbox core={stubCore({})} cowork={cowork} openCowork={openCowork} />,
  );
};

const rowOf = async (name: RegExp) =>
  screen.findByRole("button", { name }, { timeout: 3000 });

// What is open beside the list: a row offers some of the same.
const opened = () => within(screen.getByRole("region", { name: "Opened" }));

test("lists the tasks under their stages, a personal one naming the personal space", async () => {
  show({
    inbox: async () => ({
      tasks: [
        task({}),
        task({
          org: "acme",
          orgName: "Acme",
          page: "w",
          title: "Review",
          stage: "waiting" as never,
        }),
      ],
      counts,
      orgsUnread: false,
    }),
  });

  const yours = await screen.findByRole("list", { name: "Your turn" });
  const waiting = screen.getByRole("list", { name: "Waiting" });

  expect(yours.textContent).toContain("You");
  expect(waiting.textContent).toContain("Acme");
  expect(
    within(screen.getByRole("tab", { name: /Tasks/ })).getByText("1"),
  ).toBeDefined();
});

test("says the organizations' tasks are unread and still lists the personal ones", async () => {
  show({
    inbox: async () => ({ tasks: [task({})], counts, orgsUnread: true }),
  });

  expect(
    await screen.findByText("Your organizations’ tasks could not be read."),
  ).toBeDefined();
  expect(await rowOf(/Pick a day/)).toBeDefined();
});

test("answers a task's question beside the list by picking a button", async () => {
  const answer = vi.fn(async () => ({
    task: task({ stage: "delivered" as never }),
  }));
  const questions = vi.fn(async () => [question()]);
  show({ answer, questions });

  fireEvent.click(await rowOf(/Pick a day/));
  fireEvent.click(await screen.findByRole("button", { name: "Friday" }));
  expect(questions).toHaveBeenCalledWith("", "p");

  await waitFor(() =>
    expect(answer).toHaveBeenCalledWith("", "p", "q1", { button: 0 }),
  );
});

test("answers a task's question in words from the box at the foot", async () => {
  const answer = vi.fn(async () => ({
    task: task({ stage: "delivered" as never }),
  }));
  show({ answer });

  fireEvent.click(await rowOf(/Pick a day/));
  const box = await screen.findByRole("textbox", { name: "Reply to Ada" });
  fireEvent.change(box, { target: { value: "Monday" } });
  fireEvent.keyDown(box, { key: "Enter" });

  await waitFor(() =>
    expect(answer).toHaveBeenCalledWith("", "p", "q1", { words: "Monday" }),
  );
});

test("answers a second question in words before the first", async () => {
  const answer = vi.fn(async () => ({ task: task({}) }));
  show({
    questions: async () => [
      question(),
      question({ id: "q2", text: "Where?", buttons: [] }),
    ],
    answer,
  });

  fireEvent.click(await rowOf(/Pick a day/));
  const box = await screen.findByRole("textbox", {
    name: "Answer in your own words",
  });
  fireEvent.change(box, { target: { value: "Room 2" } });
  fireEvent.keyDown(box, { key: "Enter" });

  await waitFor(() =>
    expect(answer).toHaveBeenCalledWith("", "p", "q2", { words: "Room 2" }),
  );
});

test("heads the open task with who it is from and draws it as a card", async () => {
  show({});

  fireEvent.click(await rowOf(/Pick a day/));

  expect(
    await screen.findByRole("heading", { level: 2, name: "Pick a day" }),
  ).toBeDefined();
  const pane = screen.getByRole("region", { name: "Opened" });
  expect(within(pane).getAllByText("Ada").length).toBeGreaterThan(0);
  expect(within(pane).getByText("You")).toBeDefined();
});

test("opens the task's page in its space's Cowork", async () => {
  const openCowork = vi.fn();
  show(
    {
      inbox: async () => ({
        tasks: [task({ org: "acme", orgName: "Acme" })],
        counts,
        orgsUnread: false,
      }),
    },
    openCowork,
  );

  fireEvent.click(await rowOf(/Pick a day/));
  fireEvent.click(opened().getByRole("button", { name: "Open in Cowork" }));

  expect(openCowork).toHaveBeenCalledWith("acme", "p");
});

test("keeps done tasks folded, then shows what was answered and reopens one", async () => {
  const answered = question({
    answer: { button: 0, label: "Friday", by: me, at: "2026-12-22T10:00:00Z" },
    yours: false,
  });
  const finished = task({
    stage: "done" as never,
    answered,
    questions: 0,
    moves: ["reopen"] as never,
    doneAt: "2026-12-22T11:00:00Z",
  });
  const done = vi.fn(async () => ({
    tasks: [finished],
    counts,
    orgsUnread: false,
  }));
  const move = vi.fn(async () => task({}));
  show({
    inbox: async () => ({
      tasks: [],
      counts: { ...counts, yours: 0, done: 1 },
      orgsUnread: false,
    }),
    done,
    move,
    questions: async () => [answered],
  });
  await screen.findByText("No tasks for you.");
  expect(done).not.toHaveBeenCalled();

  fireEvent.click(screen.getByRole("button", { name: /^Done/ }));
  fireEvent.click(await rowOf(/Pick a day.*Friday/));
  fireEvent.click(await screen.findByRole("button", { name: "Reopen" }));

  await waitFor(() =>
    expect(move).toHaveBeenCalledWith(
      "",
      "p",
      expect.objectContaining({ move: "reopen", over: "m1" }),
    ),
  );
});

test("stops waiting for the done tasks once they cannot be read", async () => {
  show({
    inbox: async () => ({
      tasks: [],
      counts: { ...counts, yours: 0, done: 1 },
      orgsUnread: false,
    }),
    done: async () => {
      throw new Error("locked");
    },
  });
  await screen.findByText("No tasks for you.");

  fireEvent.click(screen.getByRole("button", { name: /^Done/ }));

  await screen.findByRole("alert");
  expect(screen.queryByText("Reading")).toBeNull();
});

test("marks a task done where it may be, and reads it again where it has moved since", async () => {
  const open = task({ questions: 0, moves: ["finish"] as never });
  const inbox = vi.fn(async () => ({
    tasks: [open],
    counts,
    orgsUnread: false,
  }));
  const move = vi.fn(async () => {
    throw new Error("moved since");
  });
  show({ inbox, move, questions: async () => [] });

  fireEvent.click(await rowOf(/Pick a day/));
  const reads = inbox.mock.calls.length;
  fireEvent.click(screen.getByRole("button", { name: "Mark done" }));

  await screen.findByRole("alert");
  expect(move).toHaveBeenCalledWith(
    "",
    "p",
    expect.objectContaining({ move: "finish", over: "m1" }),
  );
  await waitFor(() => expect(inbox.mock.calls.length).toBeGreaterThan(reads));
});

test("offers no way to end a task that may not be finished", async () => {
  show({
    inbox: async () => ({
      tasks: [task({ moves: ["take", "wait", "return"] as never })],
      counts,
      orgsUnread: false,
    }),
  });

  fireEvent.click(await rowOf(/Pick a day/));
  await opened().findByRole("button", { name: "Open in Cowork" });
  expect(screen.queryByRole("button", { name: "Mark done" })).toBeNull();
});

test("a notice of a page is marked read as it opens", async () => {
  const readNotice = vi.fn(async () => {});
  const openCowork = vi.fn();
  show(
    {
      notices: async () => ({
        notices: [
          {
            id: "n1",
            org: "acme",
            orgName: "Acme",
            fromServer: true,
            page: "p",
            title: "Launch plan",
            kind: "mentioned",
            by: bot,
            at: "2026-12-22T09:00:00Z",
            read: false,
          },
        ],
        orgsUnread: false,
      }),
      readNotice,
    },
    openCowork,
  );
  fireEvent.click(await screen.findByRole("tab", { name: /Notifications/ }));

  fireEvent.click(await rowOf(/Launch plan/));
  fireEvent.click(opened().getByRole("button", { name: "Open in Cowork" }));

  expect(readNotice).toHaveBeenCalledWith(true, "n1");
  expect(openCowork).toHaveBeenCalledWith("acme", "p");
});

const notice = (over: object) =>
  ({
    id: "n1",
    title: "Launch plan",
    kind: "review",
    by: bot,
    at: "2026-12-22T09:00:00Z",
    read: false,
    ...over,
  }) as unknown as document.TaskNotice;

test("marks a shared page's notice read on the server, naming its kind", async () => {
  const readNotice = vi.fn(async () => {});
  show({
    notices: async () => ({
      notices: [notice({ fromServer: true })],
      orgsUnread: false,
    }),
    readNotice,
  });
  fireEvent.click(await screen.findByRole("tab", { name: /Notifications/ }));

  fireEvent.click(await rowOf(/Launch plan.*Review/));

  expect(readNotice).toHaveBeenCalledWith(true, "n1");
});

test("says a notice could not be marked where no answer comes", async () => {
  vi.useFakeTimers({ shouldAdvanceTime: true });
  show({
    notices: async () => ({ notices: [notice({})], orgsUnread: false }),
    readNotice: () => new Promise(() => {}),
  });
  fireEvent.click(await screen.findByRole("tab", { name: /Notifications/ }));
  fireEvent.click(await rowOf(/Launch plan/));

  await vi.advanceTimersByTimeAsync(TASK_WAIT);

  expect(await screen.findByText(/no answer in time/)).toBeDefined();
});

test("says the questions could not be read where no answer comes", async () => {
  vi.useFakeTimers({ shouldAdvanceTime: true });
  show({ questions: () => new Promise(() => {}) });
  fireEvent.click(await rowOf(/Pick a day/));

  await vi.advanceTimersByTimeAsync(TASK_WAIT);

  expect((await screen.findByRole("alert")).textContent).toBe(
    "It could not be reached.",
  );
});

test("keeps a task open over a read the organizations did not answer", async () => {
  const theirs = task({ org: "acme", orgName: "Acme" });
  let unread = false;
  show({
    inbox: async () => ({
      tasks: unread ? [] : [theirs],
      counts,
      orgsUnread: unread,
    }),
  });
  fireEvent.click(await rowOf(/Pick a day/));

  unread = true;
  await screen.findByText(
    "Your organizations’ tasks could not be read.",
    {},
    { timeout: 4000 },
  );

  expect(screen.getByRole("heading", { name: "Pick a day" })).toBeDefined();
});

const commentNotice = (over: object) => ({
  id: "c1",
  page: "n-Plan",
  title: "Launch plan",
  comment: "m2",
  thread: "m1",
  kind: "mentioned",
  by: bot,
  at: "2026-12-22T09:00:00Z",
  read: false,
  ...over,
});

const pressNotice = async (
  notice: object,
  openCowork: (space: string, page: string, comment?: string) => void,
  space?: ReturnType<typeof fakeCowork>,
) => {
  const screened = show(
    {
      notices: async () => ({
        notices: [notice as never],
        orgsUnread: false,
      }),
      readNotice: async () => {},
    },
    openCowork,
    space,
  );
  fireEvent.click(await screen.findByRole("tab", { name: /Notifications/ }));
  fireEvent.click(await rowOf(/Launch plan/));
  return screened;
};

test.each([
  ["mentioned", "Mention"],
  ["replied", "Reply"],
])("a comment notice says %s in its own word", async (kind, word) => {
  await pressNotice(commentNotice({ org: "acme", kind }), () => {});

  expect((await rowOf(/Launch plan/)).textContent?.includes(word)).toBeTruthy();
});

test("pressing a notice of a personal page's comment opens its conversation", async () => {
  const openCowork = vi.fn();

  await pressNotice(commentNotice({ kind: "replied" }), openCowork);

  await waitFor(() =>
    expect(openCowork).toHaveBeenCalledWith("", "n-Plan", "m1"),
  );
});

test("a notice of a page that cannot be read says so and opens nothing", async () => {
  const openCowork = vi.fn();

  await pressNotice(commentNotice({ page: "n-gone" }), openCowork);

  expect(await screen.findByText(/could not be opened/i)).toBeTruthy();
  expect(openCowork).not.toHaveBeenCalled();
});

test("an answer that comes after the Inbox is left moves no screen", async () => {
  const openCowork = vi.fn();
  const space = fakeCowork([coworkNode("Plan", NodeType.NodePage)]);
  const get = space.pages.get;
  let answer = () => {};
  space.pages.get = (id) =>
    new Promise((done) => (answer = () => done(get(id))));
  const screened = await pressNotice(commentNotice({}), openCowork, space);

  screened.unmount();
  await act(async () => answer());

  expect(openCowork).not.toHaveBeenCalled();
});

test("says a locked keyring keeps the personal tasks out of the Inbox", async () => {
  const space = fakeCowork([]);
  space.pages.notices = async () => ({
    locked: "cowork.locked",
    damaged: "",
  });
  show({}, undefined, space);

  expect(
    await screen.findByText("Unlock this PC's keyring to use your Cowork."),
  ).toBeDefined();
});

const sam = { id: "p-sam", name: "Sam", bot: false };
const ben = { id: "p-ben", name: "Ben", bot: false };
const listed = (tasks: document.Task[]) => async () => ({
  tasks,
  counts,
  orgsUnread: false,
});

test.each(["delivered", "doing", "waiting"])(
  "names who has a task the person gave while it is %s",
  async (stage) => {
    show({
      inbox: listed([
        task({ stage: stage as never, assignee: bot, requestedBy: me }),
      ]),
    });

    const row = await rowOf(/Pick a day/);

    expect(row.textContent).toContain("Ada");
    expect(row.textContent).not.toContain("Sam");
  },
);

test.each(["doing", "waiting"])(
  "names who gave the person a task while it is %s",
  async (stage) => {
    show({
      inbox: listed([
        task({ stage: stage as never, assignee: me, requestedBy: bot }),
      ]),
    });

    const row = await rowOf(/Pick a day/);

    expect(row.textContent).toContain("Ada");
    expect(row.textContent).not.toContain("Sam");
  },
);

test("never names the person on a task that is theirs alone", async () => {
  show({
    inbox: listed([
      task({ stage: "doing" as never, assignee: me, requestedBy: me }),
    ]),
    questions: async () => [],
  });

  const row = await rowOf(/Pick a day/);
  fireEvent.click(row);
  const pane = await screen.findByRole("region", { name: "Opened" });
  await within(pane).findByRole("heading", { level: 2 });

  expect(row.textContent).not.toContain("Sam");
  expect(pane.textContent).not.toContain("Sam");
});

test("knows the person in an organization by the people of its Cowork", async () => {
  const space = fakeCowork([coworkNode("Plan", NodeType.NodePage)]);
  space.people = async () => [{ ...sam, you: true }];
  show(
    {
      inbox: listed([
        task({
          org: "acme",
          orgName: "Acme",
          stage: "doing" as never,
          assignee: sam,
          requestedBy: ben,
        }),
      ]),
    },
    undefined,
    space,
  );

  const row = await rowOf(/Pick a day/);

  await waitFor(() => expect(row.textContent).toContain("Ben"));
  expect(row.textContent).not.toContain("Sam");
});

test("names whoever asks the question that makes a task the person's turn", async () => {
  show({
    inbox: listed([
      task({
        requestedBy: me,
        assignee: bot,
        last: { id: "m2", move: "ask", by: ben, at: "2026-12-22T09:00:00Z" },
      } as never),
    ]),
    questions: async () => [question({ by: ben })],
  });

  const row = await rowOf(/Pick a day/);
  expect(row.textContent).toContain("Ben");
  fireEvent.click(row);

  expect(
    await screen.findByRole("textbox", { name: "Reply to Ben" }),
  ).toBeDefined();
});

// The latest move is then the person's own, which says nothing of whom
// the task waits for: an answer to one question of two, or a change
// made while a question is open.
test.each(["answer", "change"])(
  "names who has a task in review whose latest move is the person's %s",
  async (move) => {
    show({
      inbox: listed([
        task({
          status: "review",
          requestedBy: me,
          assignee: bot,
          last: { id: "m3", move, by: me, at: "2026-12-22T09:00:00Z" },
        } as never),
      ]),
    });

    const row = await rowOf(/Pick a day/);

    expect(row.textContent).toContain("Ada");
    expect(row.textContent).not.toContain("Sam");
  },
);

test("keeps the box of a comment being written when a question comes", async () => {
  let asked = false;
  const space = fakeCowork([]);
  // The box is for someone who may comment on the task's page.
  space.pages.get = async () =>
    ({
      id: "p",
      kind: "page",
      version: 1,
      parent: "",
      title: "Pick a day",
      body: "",
      order: 1,
      editor: "owner",
      changedAt: "2026-12-22T09:00:00Z",
      role: "edit",
    }) as never;
  const comments = {
    list: async () => ({ threads: [], comments: [], version: 1, revision: 0 }),
    add: vi.fn(),
    change: vi.fn(),
    remove: vi.fn(),
    setAside: vi.fn(),
  } as unknown as CoworkCore["comments"];
  const answer = vi.fn(async () => ({ task: task({}) }));
  const calls = {
    inbox: async () => ({
      tasks: [
        task({
          stage: (asked ? "yours" : "doing") as never,
          assignee: bot,
          requestedBy: me,
          questions: asked ? 1 : 0,
        }),
      ],
      counts,
      orgsUnread: false,
    }),
    questions: async () => (asked ? [question()] : []),
    answer,
  };
  show(calls, undefined, space, comments);

  fireEvent.click(await rowOf(/Pick a day/));
  const box = await screen.findByRole("textbox", { name: "Reply to Ada" });
  box.textContent = "Not before noon";
  fireEvent.input(box);
  asked = true;
  const own = await screen.findByRole(
    "textbox",
    { name: "Answer in your own words" },
    { timeout: 4000 },
  );

  expect(box.isConnected).toBe(true);
  expect(box.textContent).toBe("Not before noon");
  expect((own as HTMLTextAreaElement).value).toBe("");
  expect(answer).not.toHaveBeenCalled();
});

// An errand on a task of an organization, seen by the person who.
const errandShown = async (
  who: typeof sam,
  over: Partial<document.TaskErrand>,
) => {
  const space = fakeCowork([coworkNode("Plan", NodeType.NodePage)]);
  space.people = async () => [{ ...who, you: true }];
  show(
    {
      inbox: listed([
        task({
          org: "acme",
          orgName: "Acme",
          assignee: who,
          requestedBy: ben,
          mayErrand: "yes",
          errand: {
            id: "e1",
            bot: { id: "grn:loa", name: "loa", bot: true },
            owner: sam,
            state: "working",
            ...over,
          } as unknown as document.TaskErrand,
        }),
      ]),
      questions: async () => [],
      errandBots: async () => [],
    },
    undefined,
    space,
  );
  fireEvent.click(await rowOf(/Pick a day/));
  return screen.findByRole("region", { name: "Opened" });
};

test("shows the errand of another as theirs in the task opened", async () => {
  const pane = await errandShown(ben, {});

  await waitFor(() => expect(pane.textContent).toContain("Sam’s loa"));
});

test("takes the words for a bot that asks in the box at the foot", async () => {
  const pane = await errandShown(sam, {
    state: "asking",
    question: {
      id: "q1",
      kind: "decision",
      text: "Which day?",
      buttons: [{ label: "Friday", kind: "default" }],
      by: bot,
      at: "2026-12-22T09:00:00Z",
      yours: true,
    },
  } as never);

  const box = await within(pane).findByRole("textbox", { name: /loa/ });
  // Outside what scrolls, where the foot's box stands.
  expect(box.closest(".overflow-y-auto")).toBeNull();
});

test("puts an open task off for a day and brings it back", async () => {
  const defer = vi.fn(async () => {});
  const resume = vi.fn(async () => {});
  show({
    defer,
    resume,
    inbox: async () => ({
      tasks: [task({})],
      counts,
      orgsUnread: false,
    }),
  });

  fireEvent.click(await rowOf(/Pick a day/));
  fireEvent.click(await opened().findByRole("button", { name: "Later" }));
  await waitFor(() =>
    expect(defer).toHaveBeenCalledWith("", "p", expect.any(String)),
  );
  const [, , until] = defer.mock.calls[0] as unknown as string[];
  expect(Date.parse(until) - Date.now()).toBeGreaterThan(23 * 60 * 60 * 1000);
  expect(resume).not.toHaveBeenCalled();
});

test("offers to bring back a task that was put off", async () => {
  const resume = vi.fn(async () => {});
  show({
    resume,
    inbox: async () => ({
      tasks: [task({ later: "2026-12-30T09:00:00Z" } as never)],
      counts,
      orgsUnread: false,
    }),
  });

  fireEvent.click(await rowOf(/Pick a day/));
  fireEvent.click(await opened().findByRole("button", { name: "Bring back" }));
  await waitFor(() => expect(resume).toHaveBeenCalledWith("", "p"));
});

// The applications to review are among the notifications.
test.each([
  [false, "false"],
  [true, "true"],
])("opened to review (%s) shows the notifications: %s", async (review, on) => {
  const cowork: CoworkCore = {
    coworkSpace: () => fakeCowork([]),
    tasks: calls({}),
  };
  render(<Inbox core={stubCore({})} cowork={cowork} review={review} />);

  const tab = await screen.findByRole("tab", { name: /Notifications/ });
  expect(tab.getAttribute("aria-selected")).toBe(on);
});

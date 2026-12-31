import { CoworkProvider, type CoworkEnv } from "@garam/design/cowork/env/env";
import { forgetUnsent } from "@garam/design/cowork/window/unsent";
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import type * as core from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/document";
import {
  Kind,
  type Participant,
} from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/participant";

import { LooksContext } from "../components/HubAvatar";
import { TaskRows } from "./InboxTasks";
import { TaskErrand } from "./TaskErrand";
import { TASK_CHANGED, type TaskCalls, taskCalls } from "../core/tasks";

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
    last: { id: "m1", at: "2026-12-01T09:00:00Z" },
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

// What the box for words to a bot asks of the screens around it.
const env = {
  tasks: {
    port: { readReply: async () => "", keepReply: async () => {} },
  },
} as unknown as CoworkEnv;

function show(
  of: core.Task,
  over: Partial<TaskCalls> = {},
  openChat?: (participant: string) => void,
  viewer = "u-1",
  answerIn?: HTMLElement,
  looks: ReadonlyMap<string, string> = new Map(),
  signedIn?: CoworkEnv["signedIn"],
) {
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
    errandStopped: vi.fn(async () => ""),
    startBot: vi.fn(async () => {}),
    ...over,
  };
  const changed = vi.fn();
  const view = render(
    <LooksContext.Provider value={looks}>
      <CoworkProvider env={{ ...env, signedIn }}>
        <TaskErrand
          calls={calls}
          task={of}
          participants={here}
          viewer={viewer}
          answerIn={answerIn}
          buttonAt={document.body}
          newBot={vi.fn()}
          changed={changed}
          openChat={openChat}
        />
      </CoworkProvider>
    </LooksContext.Provider>,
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

const unable = (reason: string) => ({
  errandBots: vi.fn(async () => [
    { grn: "grn:loa", name: "loa", off: false, pc: "study", unable: reason },
  ]),
});

test.each([
  ["planNotPersonal", "Only a personal Max or Pro account can do this"],
  ["keyGiven", "Can’t do this on an API key added under AI accounts yet"],
  ["paused", "The bot is paused"],
  ["workspace", "Can’t do this in this bot’s workspace yet"],
  ["keyLimit", "Today’s limit is used up"],
  ["usageLimit", "The usage limit is used up"],
  ["checking", "Checking whether this bot can do this"],
  ["noModelKey", "This bot has no API key to use"],
  ["modelKeysUnlisted", "This bot’s API key could not be checked"],
  ["engineManaged", "Can’t do this on a PC a company manages yet"],
  ["engineNotConfined", "Its engine can’t do this yet"],
  ["signInNeeded", "Sign in under AI accounts in Settings"],
  ["engineUnanswered", "The account’s plan could not be confirmed"],
  ["developerMode", "Can’t do this while a bot on this PC has isolation off"],
  ["daemonOlder", "Update garam-bot on this PC"],
  ["aLaterReason", "Can’t do this right now"],
])("does not offer a bot its PC says %s of", async (reason, said) => {
  const { calls } = show(task(), unable(reason));
  await menu();
  expect(rows().map((row) => row.textContent)).toEqual([`loa${said}`]);
  fireEvent.click(rows()[0]);
  expect(calls.assignErrand).not.toHaveBeenCalled();
});

test("says why a task given to such a bot waits", async () => {
  const waiting = task({ errand: errand({ state: "waiting" }) });
  show(waiting, unable("planNotPersonal"));
  expect(
    await screen.findByText("Only a personal Max or Pro account can do this"),
  ).toBeTruthy();
  expect(
    line("Given to loaOnly a personal Max or Pro account can do this"),
  ).toBeTruthy();
  cleanup();

  // Another's bot of the same name says nothing of this PC's.
  const calls = unable("planNotPersonal");
  show(waiting, calls, undefined, "u-2");
  await waitFor(() => expect(calls.errandBots).toHaveBeenCalled());
  expect(
    screen.queryByText("Only a personal Max or Pro account can do this"),
  ).toBeNull();
});

test("shows the owner their own words a bot asks to copy", async () => {
  const asking = (yours: boolean) =>
    task({
      errand: errand({
        state: "asking",
        question: {
          id: "q1",
          kind: "copy",
          by: { id: "grn:loa", name: "loa" },
          at: "2026-12-01T09:00:00Z",
          yours,
          skill: "report",
          length: 120,
        } as core.ErrandQuestion,
      }),
    });
  const errandPassage = vi.fn(async () => "Weigh every figure.");
  show(asking(true), { errandPassage });
  expect(await screen.findByText("Weigh every figure.")).toBeTruthy();
  expect(errandPassage).toHaveBeenCalledExactlyOnceWith(
    "acme",
    "p",
    "grn:loa",
    "q1",
  );
  cleanup();

  errandPassage.mockClear();
  show(asking(false), { errandPassage }, undefined, "u-2");
  expect(errandPassage).not.toHaveBeenCalled();
  cleanup();

  // A PC that keeps none, as another's of the owner, draws the card.
  show(asking(true), { errandPassage: vi.fn(async () => undefined) });
  expect(await screen.findByText("120 characters")).toBeTruthy();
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
  localStorage.setItem("garam:errand-picks", JSON.stringify(["grn:kai"]));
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
    {},
    undefined,
    "u-2",
  );
  expect(screen.getByText("bot-2")).toBeTruthy();
  expect(screen.queryByText("나루")).toBeNull();
});

test.each([
  ["waiting", "loa starts when its PC is on"],
  ["asking", "loa has a question"],
  ["stopped", "What loa was given has stopped"],
  ["given", "Given to loa"],
  ["something new", "Given to loa"],
])("says of an errand that is %s", (state, said) => {
  show(task({ errand: errand({ state }) }));
  expect(line(said)).toBeTruthy();
});

test("says whose bot it is to who is not its owner", () => {
  show(
    task({ mayErrand: "not_assignee", errand: errand() }),
    {},
    undefined,
    "u-2",
  );
  expect(line("Sam’s loa is doing it")).toBeTruthy();
});

// Errands off, or refused to the caller, are not "not the assignee": only
// who the person is says whose the errand is.
test.each([
  ["working", "Sam’s loa is doing it"],
  ["asking", "The owner has been asked"],
])("shows an errand that is %s as its owner's to another", (state, said) => {
  const of =
    state === "asking"
      ? asking({ kind: "read", yours: false, buttons: null })
      : errand({ state });
  show(task({ mayErrand: "off", errand: of }), {}, undefined, "u-2");
  expect(state === "asking" ? screen.getByText(said) : line(said)).toBeTruthy();
});

test.each([
  ["their question", "asking"],
  ["their task", "working"],
])("takes it as the person's own by %s until they are known", (_, state) => {
  show(
    task({
      errand: state === "asking" ? asking({ yours: true }) : errand({ state }),
    }),
    {},
    undefined,
    "",
  );
  expect(document.body.textContent).not.toContain("Sam’s");
  expect(screen.queryByText("The owner has been asked")).toBeNull();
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

const asking = (
  question: Partial<core.ErrandQuestion> = {},
  bot = errand().bot,
) =>
  errand({
    state: "asking",
    bot,
    question: {
      id: "q1",
      kind: "question",
      text: "Is the fee right?",
      buttons: [{ label: "It is", kind: "primary" }] as NonNullable<
        core.ErrandQuestion["buttons"]
      >,
      by: bot,
      at: "2026-12-22T05:00:00Z",
      yours: true,
      ...question,
    },
  });
const press = (name: string) =>
  fireEvent.click(screen.getByRole("button", { name }));

test("answers the bot's question with its button or in other words", async () => {
  // The bot still asks after the first answer, so the box stays.
  const answerErrand = vi.fn(async () => task({ errand: asking() }));
  show(task({ errand: asking() }), { answerErrand });
  expect(screen.getByText("Is the fee right?")).toBeTruthy();
  press("It is");
  await waitFor(() =>
    expect(answerErrand).toHaveBeenCalledWith("e1", "q1", { button: 0 }),
  );
  const box = screen.getByRole("textbox", { name: "Answer loa" });
  fireEvent.change(box, { target: { value: "Ask the carrier" } });
  fireEvent.keyDown(box, { key: "Enter" });
  await waitFor(() =>
    expect(answerErrand).toHaveBeenLastCalledWith("e1", "q1", {
      words: "Ask the carrier",
    }),
  );
});

test("keeps an answer being typed as its screen is left and come back to", () => {
  const signedIn = { person: "u-1", org: "acme" };
  const of = task({ errand: asking() });
  const box = () => screen.getByRole("textbox", { name: "Answer loa" });
  const { unmount } = show(
    of,
    {},
    undefined,
    "u-1",
    undefined,
    undefined,
    signedIn,
  );
  fireEvent.change(box(), { target: { value: "Ask the carrier" } });

  unmount();
  show(of, {}, undefined, "u-1", undefined, undefined, signedIn);

  expect((box() as HTMLTextAreaElement).value).toBe("Ask the carrier");
  forgetUnsent();
});

test("lets the bot read what it asked to", async () => {
  const answerErrand = vi.fn(async () => task());
  show(
    task({
      errand: asking({
        kind: "read",
        buttons: null,
        pages: [{ id: "p2", title: "Price list" }],
        readers: [],
      }),
    }),
    { answerErrand },
  );
  expect(screen.getByText("Price list")).toBeTruthy();
  press("Let it read");
  await waitFor(() =>
    expect(answerErrand).toHaveBeenCalledExactlyOnceWith("e1", "q1", {
      press: "let",
    }),
  );
});

test("starts over, and takes no words, where more would read", async () => {
  const answerErrand = vi.fn(async () => task());
  show(task({ errand: asking({ kind: "readers", buttons: null }) }), {
    answerErrand,
  });
  expect(screen.queryByRole("textbox")).toBeNull();
  press("Start over");
  await waitFor(() =>
    expect(answerErrand).toHaveBeenCalledExactlyOnceWith("e1", "q1", {
      press: "start_over",
    }),
  );
});

test("tells who is not the owner that the owner was asked", () => {
  show(
    task({
      mayErrand: "not_assignee",
      errand: asking({ kind: "read", yours: false, buttons: null }),
    }),
    {},
    undefined,
    "u-2",
  );
  expect(screen.getByText("The owner has been asked")).toBeTruthy();
  expect(screen.queryByRole("button")).toBeNull();
  expect(screen.queryByRole("textbox")).toBeNull();
});

const handedBack = {
  kind: "handed_back",
  buttons: null,
  handedBack: {
    done: "Checked the lines.",
    left: "The rate",
    why: "No shell.",
  },
};

test("opens the chat of this PC's bot that handed the task back", () => {
  const openChat = vi.fn();
  const bot = { id: "grn:naru", name: "bot-2", bot: true };
  show(task({ errand: asking(handedBack, bot) }), {}, openChat);
  press("Continue with 나루 in chat");
  expect(openChat).toHaveBeenCalledExactlyOnceWith("bot-2");
});

test("says to go on at the PC of a bot that is not of this one", () => {
  show(task({ errand: asking(handedBack) }), {}, vi.fn());
  expect(
    screen.getByText("Continue with loa in chat on the PC it runs on."),
  ).toBeTruthy();
});

test("starts a stopped errand again at the run it was at", async () => {
  const restartErrand = vi.fn(async () => task());
  show(task({ errand: errand({ state: "stopped", run: 3 }) }), {
    restartErrand,
  });
  press("Start again");
  await waitFor(() =>
    expect(restartErrand).toHaveBeenCalledExactlyOnceWith("e1", 3),
  );
});

test("starts the paused bot of a task that waits, which then goes on", async () => {
  const startBot = vi.fn(async () => {});
  const restartErrand = vi.fn(async () => task());
  show(task({ errand: errand({ state: "waiting", run: 0 }) }), {
    ...unable("paused"),
    startBot,
    restartErrand,
  });
  fireEvent.click(await screen.findByRole("button", { name: "Resume" }));
  await waitFor(() => expect(startBot).toHaveBeenCalledExactlyOnceWith("loa"));
  expect(line("Given to loaThe bot is paused")).toBeTruthy();
  expect(restartErrand).not.toHaveBeenCalled();
});

test("starts the bot and then the errand its pause stopped", async () => {
  const done: string[] = [];
  show(task({ errand: errand({ state: "stopped", run: 2 }) }), {
    ...unable("paused"),
    errandStopped: vi.fn(async () => "paused"),
    startBot: vi.fn(async () => void done.push("bot")),
    restartErrand: vi.fn(async () => {
      done.push("errand");
      return task();
    }),
  });
  const button = await screen.findByRole("button", { name: "Resume" });
  expect(line("What loa was given has stoppedThe bot is paused")).toBeTruthy();
  fireEvent.click(button);
  await waitFor(() => expect(done).toEqual(["bot", "errand"]));
});

test("starts no errand again where the bot could not be started", async () => {
  const restartErrand = vi.fn(async () => task());
  show(task({ errand: errand({ state: "stopped", run: 2 }) }), {
    ...unable("paused"),
    errandStopped: vi.fn(async () => ""),
    startBot: vi.fn(async () => {
      throw new Error("no daemon");
    }),
    restartErrand,
  });
  fireEvent.click(await screen.findByRole("button", { name: "Resume" }));
  expect((await screen.findByRole("alert")).textContent).toBe(
    "That did not go through. Try again.",
  );
  expect(restartErrand).not.toHaveBeenCalled();
});

test.each([
  ["paused", "It stopped when the bot was paused"],
  ["keyLimit", "It used up the day’s limit"],
  ["usageLimit", "It used up the usage limit"],
  ["noModelKey", "This bot has no API key to use"],
])("says a run ended for %s", async (why, said) => {
  const errandStopped = vi.fn(async () => why);
  show(task({ errand: errand({ state: "stopped", run: 2 }) }), {
    errandStopped,
  });
  expect(await screen.findByText(said)).toBeTruthy();
  expect(errandStopped).toHaveBeenCalledExactlyOnceWith("e1", 2);
  expect(screen.getByRole("button", { name: "Start again" })).toBeTruthy();
});

test("says that a task no PC began in seven days could not start", () => {
  const errandStopped = vi.fn(async () => "paused");
  show(task({ errand: errand({ state: "stopped", run: 0 }) }), {
    errandStopped,
  });
  expect(screen.getByText("It could not start for 7 days")).toBeTruthy();
  expect(errandStopped).not.toHaveBeenCalled();
});

test("looks again at a bot that is being checked", async () => {
  vi.useFakeTimers({ shouldAdvanceTime: true });
  const errandBots = vi
    .fn()
    .mockResolvedValue([{ grn: "grn:loa", name: "loa", off: false }])
    .mockResolvedValueOnce([
      { grn: "grn:loa", name: "loa", off: false, unable: "checking" },
    ]);
  show(task({ errand: errand({ state: "waiting" }) }), { errandBots });
  await screen.findByText("Checking whether this bot can do this");
  await vi.advanceTimersByTimeAsync(5000);
  await waitFor(() => expect(errandBots).toHaveBeenCalledTimes(2));
  await waitFor(() =>
    expect(line("loa starts when its PC is on")).toBeTruthy(),
  );
  await vi.advanceTimersByTimeAsync(20000);
  expect(errandBots).toHaveBeenCalledTimes(2);
  vi.useRealTimers();
});

test("says the task moved where the question was answered already", async () => {
  show(task({ errand: asking() }), {
    answerErrand: vi.fn(async () => {
      throw new Error("refused", { cause: { code: "cowork.answered" } });
    }),
  });
  press("It is");
  expect((await screen.findByRole("alert")).textContent).toBe(
    "The task changed meanwhile. Look at it again.",
  );
});

// Handed back, the task is another's, who has a bot of the same id on
// their own PC.
test.each([
  ["to the person it was written for", "u-1", "yes", "나루"],
  ["to the new assignee", "u-2", "yes", "bot-2"],
  ["to a reader", "u-3", "not_assignee", "bot-2"],
] as const)("says who wrote %s", (_, viewer, may, name) => {
  show(
    task({
      mayErrand: may,
      last: {
        id: "m2",
        move: "finish",
        by: { id: "grn:naru", name: "bot-2", bot: true },
        for: { id: "u-1", name: "Sam", bot: false },
        at: "2026-12-22T06:00:00Z",
        note: "Same as November.",
      } as core.Task["last"],
    }),
    {},
    undefined,
    viewer,
  );
  expect(screen.getByText("Same as November.")).toBeTruthy();
  expect(screen.getByText(name).parentElement?.textContent).toBe(
    `${name} wrote this for Sam`,
  );
});

test.each(["cowork.errand_over", "cowork.task_moved"])(
  "says the task moved where the answer met %s",
  async (code) => {
    show(task({ errand: asking() }), {
      answerErrand: vi.fn(async () => {
        throw new Error("refused", { cause: { code } });
      }),
    });
    press("It is");
    expect((await screen.findByRole("alert")).textContent).toBe(
      "The task changed meanwhile. Look at it again.",
    );
  },
);

test("sends one answer for two presses, and locks the box meanwhile", () => {
  const answerErrand = vi.fn(() => new Promise<core.Task>(() => {}));
  show(task({ errand: asking() }), { answerErrand: answerErrand as never });
  const box = screen.getByRole<HTMLTextAreaElement>("textbox");
  fireEvent.change(box, { target: { value: "Ask the carrier" } });
  const button = screen.getByRole("button", { name: "It is" });
  fireEvent.click(button);
  fireEvent.click(button);
  expect(box.readOnly).toBe(true);
  fireEvent.keyDown(box, { key: "Enter" });
  expect(answerErrand).toHaveBeenCalledOnce();
});

test("shows the task the answer came back with, and tells the menu", async () => {
  const told = vi.fn();
  addEventListener(TASK_CHANGED, told);
  show(task({ errand: asking() }), {
    answerErrand: vi.fn(async () => task({ errand: errand() })),
  });
  press("It is");
  await waitFor(() => expect(line("loa is doing it for you")).toBeTruthy());
  expect(screen.queryByRole("button", { name: "It is" })).toBeNull();
  expect(told).toHaveBeenCalled();
  removeEventListener(TASK_CHANGED, told);
});

test("answers from the box at the foot of the task", async () => {
  const foot = document.body.appendChild(document.createElement("div"));
  const answerErrand = vi.fn(async () => task());
  show(task({ errand: asking() }), { answerErrand }, undefined, "u-1", foot);
  const box = within(foot).getByRole("textbox", { name: "Answer loa" });
  fireEvent.change(box, { target: { value: "Ask the carrier" } });
  fireEvent.keyDown(box, { key: "Enter" });
  await waitFor(() =>
    expect(answerErrand).toHaveBeenCalledExactlyOnceWith("e1", "q1", {
      words: "Ask the carrier",
    }),
  );
  foot.remove();
});

test("sends no answer longer than one may be", () => {
  const answerErrand = vi.fn();
  show(task({ errand: asking() }), { answerErrand });
  const box = screen.getByRole("textbox");
  fireEvent.change(box, { target: { value: "가".repeat(2001) } });
  fireEvent.keyDown(box, { key: "Enter" });
  expect(screen.getByRole("alert").textContent).toBe("The answer is too long.");
  expect(answerErrand).not.toHaveBeenCalled();
});

test("says on the row that the bot handed the task back", () => {
  const { container } = listed(
    task({
      stage: "yours" as core.Task["stage"],
      title: "Fees",
      assignee: mine,
      requestedBy: mine,
      errand: asking(handedBack, bot2),
    }),
  );
  expect(container.textContent).toContain("나루 handed it back");
});

test("offers no bot for a task that is done", () => {
  const { calls } = show(task({ status: "done" as core.Task["status"] }));
  expect(screen.queryByRole("button")).toBeNull();
  expect(calls.errandBots).not.toHaveBeenCalled();
});

const layers = (at: Element) =>
  Array.from(at.querySelectorAll("img"), (one) => one.dataset.layer);

test("draws another's bot with the look garam answered", () => {
  const look = { color: "rose", tool: "pencil" };
  const { container } = show(
    task({
      mayErrand: "not_assignee",
      errand: errand({
        bot: { id: "grn:naru", name: "bot-2", bot: true, look },
      }),
    }),
    {},
    undefined,
    "u-2",
  );
  expect(layers(container)).toEqual(["body-rose", "tool-pencil"]);
});

const NOW = new Map([
  ["bot-2", '{"color":"teal","head":"cap","face":null,"tool":null}'],
]);
const PICKED = {
  id: "grn:naru",
  name: "bot-2",
  bot: true,
  look: { color: "rose" },
};

test.each([
  ["line", task({ errand: errand({ bot: PICKED }) })],
  [
    "question",
    task({
      errand: errand({
        bot: PICKED,
        state: "asking",
        question: {
          id: "q-1",
          kind: "question",
          text: "Which one?",
          by: PICKED,
          yours: true,
        } as unknown as core.ErrandQuestion,
      }),
    }),
  ],
])("draws this PC's bot on the errand's %s as it was picked", async (_, of) => {
  const { container } = show(of, {}, undefined, "u-1", undefined, NOW);
  expect(layers(container)).toEqual(["body-rose"]);
  // The button that names the bot that has the task stands in the body.
  expect(layers(screen.getByRole("button", { name: /나루/ }))).toEqual([
    "body-rose",
  ]);
});

test("draws the bot that has the task as it was picked where the list has it otherwise", async () => {
  const { container } = show(
    task({ errand: errand({ bot: PICKED }) }),
    {
      errandBots: vi.fn(async () => [
        {
          grn: "grn:naru",
          name: "bot-2",
          off: false,
          status: "online",
          look: { color: "lime" },
        },
      ]),
    },
    undefined,
    "u-1",
    undefined,
    NOW,
  );
  // The bot's status comes with the list.
  await waitFor(() =>
    expect(screen.getAllByRole("img", { name: /.+/ }).length).toBeGreaterThan(
      0,
    ),
  );
  expect(layers(container)).toEqual(["body-rose"]);
  expect(layers(screen.getByRole("button", { name: /나루/ }))).toEqual([
    "body-rose",
  ]);
});

test("draws this PC's bot as it is now where garam answered no look, and in the menu", async () => {
  const { container } = show(
    task({ errand: errand({ bot: { ...PICKED, look: null } }) }),
    {},
    undefined,
    "u-1",
    undefined,
    NOW,
  );
  expect(layers(container)).toEqual(["body-teal", "head-cap"]);
  cleanup();

  show(
    task(),
    {
      errandBots: vi.fn(async () => [
        { grn: "grn:naru", name: "bot-2", off: false, look: { color: "lime" } },
      ]),
    },
    undefined,
    "u-1",
    undefined,
    NOW,
  );
  await menu();
  expect(layers(rows()[0])).toEqual(["body-teal", "head-cap"]);
});

test("draws a bot of another PC in the menu with the look garam answered", async () => {
  show(task(), {
    errandBots: vi.fn(async () => [
      { grn: "grn:loa", name: "loa", off: false, look: { color: "lime" } },
    ]),
  });
  await menu();
  expect(layers(rows()[0])).toEqual(["body-lime"]);
});

test("draws an errand's bot on a row of the inbox with the look garam answered", () => {
  const by = { ...PICKED, id: "grn:naru" };
  const { container } = listed(
    task({
      stage: "yours" as core.Task["stage"],
      assignee: mine,
      requestedBy: another,
      last: { id: "m1", move: "return", by, at: "2026-12-01T09:00:00Z" },
    } as unknown as Partial<core.Task>),
  );
  expect(layers(container)).toEqual(["body-rose"]);
});

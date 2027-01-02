import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { forgetHeld } from "@garam/design/hooks/use-held";
import { afterEach, expect, test, vi } from "vitest";

import {
  Kind as MessageKind,
  State,
} from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/message";
import { Origin } from "../../bindings/github.com/garamsh/garam/bot/api/daemon/v1alpha1";
import { BotList } from "../bots/BotList";
import { Chat } from "./Chat";
import {
  type Entry,
  EventKind,
  type HubStep,
  type HubWork,
  Kind,
  type Participant,
  TaskState,
} from "../core/hub";
import { type Bot, type Core, Fault, ListingState } from "../core/place";
import { stubCore } from "../testing/stubCore";
import { drawnStep, LIST_EVERY } from "./works";

afterEach(() => {
  cleanup();
  forgetHeld();
  vi.useRealTimers();
});

const who = (id: string, kind: Participant["kind"], name: string) => ({
  id,
  kind,
  name,
  role: "",
  look: "",
});
const owner = who("owner", Kind.KindPerson, "Sam");
const ada = who("ada", Kind.KindBot, "ada");

const ago = (seconds: number) =>
  new Date(Date.now() - seconds * 1000).toISOString();

const entry = (over: Partial<Entry>): Entry => ({
  id: "1",
  kind: MessageKind.KindChat,
  sender: "owner",
  recipient: "ada",
  group: "",
  body: "Run the payment tests\nand tell me",
  repliedTo: "",
  Card: "",
  sentAt: ago(120),
  state: State.StateSent,
  task: TaskState.TaskGiven,
  ...over,
});

const work = (over: Partial<HubWork> = {}): HubWork => ({
  message: "1",
  bot: "ada",
  name: "Payment tests",
  state: "running" as HubWork["state"],
  startedAt: ago(48),
  newsAt: ago(1),
  steps: 1,
  ...over,
});

const step = (over: Partial<HubStep> = {}): HubStep => ({
  id: "s1",
  kind: "command",
  command: "pnpm test",
  state: "running",
  startedAt: ago(40),
  output: "17 passed",
  ...over,
});

const bot = (working: boolean): Bot => ({
  name: "ada",
  owner: "",
  origin: Origin.OriginFile,
  revision: "1",
  role: "",
  harness: "claude-code",
  model: "",
  stopped: false,
  stopping: false,
  activity: working
    ? { current: { summary: "Writing", startedAt: ago(48) }, finished: [] }
    : { finished: [] },
  available: { status: "True", reason: "Ready", since: ago(900) },
  fault: Fault.NoFault,
});

const coreOf = ({
  works = [work()],
  entries = [entry({})],
  working = true,
  ...over
}: Omit<Partial<Core>, "works"> & {
  works?: HubWork[];
  entries?: Entry[];
  working?: boolean;
}) =>
  stubCore({
    participants: async () => [ada, owner],
    conversation: async () => entries,
    listBots: async () => ({
      state: ListingState.ListingRead,
      bots: [bot(working)],
      detail: "",
      user: "",
      daemonOlder: false,
    }),
    works: async () => works,
    chatWorks: async () => works,
    workSteps: async () => [step()],
    ...over,
  });

const chat = (core: Core) =>
  render(
    <Chat
      finding={false}
      setFinding={() => {}}
      profile={() => null}
      newBot={() => {}}
      signInToClaude={() => {}}
      core={core}
    />,
  );

const card = () => screen.findByRole("region", { name: "Current work" });
const panel = () => screen.getByRole("complementary", { name: "This chat" });

test("draws the work in hand at the chat's foot, with its count in the head, and opens a step's output in the panel", async () => {
  chat(
    coreOf({
      works: [work({ done: 17, total: 42 })],
      conversationEvents: async () => [
        {
          id: "s",
          kind: EventKind.EventWorkerStart,
          sender: "ada",
          task: "1",
          tool: "",
          body: "",
          at: new Date().toISOString(),
        },
      ],
    }),
  );

  const head = within(await card()).getByRole("button", { expanded: true });
  expect(head.textContent).toContain("Payment tests");
  expect(head.textContent).toContain("17 of 42");
  // The card says what is done; no line under the message says it too.
  expect(screen.queryByText("Working")).toBeNull();

  fireEvent.click(
    await within(await card()).findByRole("button", { name: /Run command/ }),
  );
  expect(
    within(panel()).getByRole("heading", { name: "Run command" }),
  ).toBeTruthy();
  expect(
    within(panel()).getByRole("region", { name: "Output" }).textContent,
  ).toContain("17 passed");
});

test.each([
  ["its bot named", { name: "Run the tests" }, "Run the tests"],
  [
    "only asked of it",
    { name: "", asked: "Run the **payment** tests\nand tell me" },
    "Run the payment tests",
  ],
  [
    "a worker's news began",
    {
      name: "",
      asked: "[From garam, not the owner] a worker ended",
      woke: {
        messages: 0,
        tasks: 0,
        names: [],
        workers: {
          from: "t1",
          ended: [{ id: "w1", name: "intro", turn: "t2", how: "done" }],
        },
      },
    },
    "Started on word from its workers: intro",
  ],
  ["nothing is known of", { name: "" }, "Working"],
])(
  "calls a work %s the same in the chat and in the list",
  async (_, of, called) => {
    chat(coreOf({ works: [work(of as Partial<HubWork>)], entries: [] }));

    expect((await card()).textContent).toContain(called);
    const row = within(screen.getByRole("list", { name: "Chats" })).getByRole(
      "listitem",
    );
    await waitFor(() => expect(row.textContent).toContain(called));
    expect(row.textContent).not.toContain("and tell me");
  },
);

test("stops the work with the send button while nothing is written", async () => {
  const stopWork = vi.fn(async () => {});
  chat(coreOf({ stopWork }));

  const stop = await screen.findByRole("button", { name: "Stop this work" });
  fireEvent.change(screen.getByRole("textbox"), { target: { value: "hi" } });
  expect(screen.queryByRole("button", { name: "Stop this work" })).toBeNull();
  fireEvent.change(screen.getByRole("textbox"), { target: { value: "" } });
  await act(async () => {
    fireEvent.click(stop);
  });
  expect(stopWork).toHaveBeenCalledWith("1");
});

test("says a work is stopping until it ends, and takes no second stop", async () => {
  chat(coreOf({ works: [work({ state: "stopping" as HubWork["state"] })] }));

  expect((await card()).textContent).toContain("Stopping");
  expect(screen.queryByRole("button", { name: "Stop this work" })).toBeNull();
});

const coded = (code: string) =>
  new Error("the core's own words", { cause: { code } });

test("says in the person's words why a stop did not go, while that work runs", async () => {
  let works = [work()];
  chat(
    coreOf({
      chatWorks: async () => works,
      stopWork: async () => {
        throw coded("message.stop_refused");
      },
    }),
  );
  fireEvent.click(
    await screen.findByRole("button", { name: "Stop this work" }),
  );
  expect((await screen.findByRole("alert")).textContent).toBe(
    "Couldn’t stop the work: This account may not stop this bot’s work. Ask the bot’s owner on this PC.",
  );

  works = [work({ state: "done" as HubWork["state"], endedAt: ago(0) })];
  await waitFor(() => expect(screen.queryByRole("alert")).toBeNull(), {
    timeout: 4_000,
  });
});

test("says nothing of a stop of a work that had ended", async () => {
  const stopWork = vi.fn(async () => {
    throw coded("message.work_ended");
  });
  chat(coreOf({ stopWork }));
  fireEvent.click(
    await screen.findByRole("button", { name: "Stop this work" }),
  );
  await act(() => new Promise((done) => setTimeout(done, 20)));
  expect(stopWork).toHaveBeenCalled();
  expect(screen.queryByRole("alert")).toBeNull();
});

test("says why a stop kept for later was refused", async () => {
  chat(coreOf({ works: [work({ stopFailure: "message.stop_unsupported" })] }));
  expect((await screen.findByRole("alert")).textContent).toContain(
    "too old to stop work",
  );
});

test.each([
  [
    "the works",
    {
      chatWorks: async () => {
        throw new Error("the disk is full");
      },
    },
  ],
  [
    "the steps of the work in hand",
    {
      workSteps: async () => {
        throw new Error("the disk is full");
      },
    },
  ],
])("says that %s could not be read", async (_, given) => {
  chat(coreOf(given));
  expect((await screen.findByRole("alert")).textContent).toContain(
    "the disk is full",
  );
});

test("reads a chat's works in a hidden window only while one runs", async () => {
  vi.useFakeTimers({ shouldAdvanceTime: true });
  let works = [work()];
  const chatWorks = vi.fn(async () => works);
  chat(coreOf({ chatWorks }));
  await card();
  const hidden = vi
    .spyOn(document, "visibilityState", "get")
    .mockReturnValue("hidden");
  const reads = () => chatWorks.mock.calls.length;
  let before = reads();
  await act(() => vi.advanceTimersByTimeAsync(5_000));
  expect(reads()).toBeGreaterThan(before);

  works = [work({ state: "done" as HubWork["state"], endedAt: ago(0) })];
  await act(() => vi.advanceTimersByTimeAsync(3_000));
  before = reads();
  await act(() => vi.advanceTimersByTimeAsync(10_000));
  expect(reads()).toBe(before);
  hidden.mockRestore();
});

// A daemon that tells no steps tells no news of a work either.
const untold = (over: Partial<HubWork> = {}) =>
  work({
    name: "",
    steps: 0,
    newsAt: undefined,
    state: "failed" as HubWork["state"],
    endedAt: ago(20),
    ...over,
  });

test("says nothing of an ended work whose daemon told no steps, unless it was stopped", async () => {
  chat(
    coreOf({
      working: false,
      entries: [
        entry({ task: TaskState.TaskFailed }),
        entry({ id: "3", body: "And the build", task: TaskState.TaskDone }),
      ],
      works: [
        untold(),
        untold({ message: "3", state: "stopped" as HubWork["state"] }),
      ],
    }),
  );
  // Every read answers at once, so the chat is drawn once what they set
  // off has run: turns of the queue, however slow the machine, where a
  // wait by the clock runs out on a slow one.
  for (let turn = 0; turn < 10; turn++) await act(async () => {});
  screen.getByRole("button", { name: "Show what ada is doing: 1" });
  // The stopped one's line, and none for the failed one.
  expect(screen.getAllByRole("img", { name: "Stopped" })).toHaveLength(1);
  expect(screen.queryByRole("img", { name: "Failed" })).toBeNull();
});

test.each([
  [
    "a daemon that tells nothing of it",
    { works: [work({ name: "", steps: 0, newsAt: undefined })] },
  ],
  ["a bot that is stopped", { working: false }],
])("draws no card and no stop for %s", async (_, given) => {
  const workSteps = vi.fn(async () => []);
  chat(coreOf({ ...given, workSteps }));

  await screen.findByText("Run the payment tests", { exact: false });
  await act(() => new Promise((done) => setTimeout(done, 20)));
  expect(screen.queryByRole("region", { name: "Current work" })).toBeNull();
  expect(screen.queryByRole("button", { name: "Stop this work" })).toBeNull();
  expect(workSteps).not.toHaveBeenCalled();
});

test("reads no step of a work before the chat was read", async () => {
  const workSteps = vi.fn(async () => [step()]);
  chat(coreOf({ conversation: () => new Promise<never>(() => {}), workSteps }));

  await act(() => new Promise((done) => setTimeout(done, 20)));
  expect(workSteps).not.toHaveBeenCalled();
});

test("says an ended work in a line above its answer, and reads its steps once it is opened", async () => {
  const workSteps = vi.fn(async () => [
    step({ state: "done", endedAt: ago(1) }),
  ]);
  chat(
    coreOf({
      working: false,
      entries: [
        entry({ task: TaskState.TaskDone }),
        entry({ id: "3", body: "And the build", task: TaskState.TaskDone }),
        entry({
          id: "2",
          sender: "ada",
          recipient: "owner",
          body: "All passed",
          repliedTo: "1",
          Card: "",
          task: TaskState.$zero,
        }),
      ],
      works: [
        work({
          name: "",
          asked: "Run the payment tests\nand tell me",
          state: "done" as HubWork["state"],
          startedAt: ago(100),
          endedAt: ago(20),
          steps: 4,
        }),
      ],
      workSteps,
    }),
  );

  const line = await screen.findByRole("button", { name: /4 steps/ });
  expect(line.textContent).toContain("1 min 20 sec");
  // Above the answer, and not under the message it answers.
  expect(line.compareDocumentPosition(screen.getByText("All passed"))).toBe(
    Node.DOCUMENT_POSITION_FOLLOWING,
  );
  expect(line.compareDocumentPosition(screen.getByText("And the build"))).toBe(
    Node.DOCUMENT_POSITION_PRECEDING,
  );
  expect(workSteps).not.toHaveBeenCalled();

  fireEvent.click(line);
  await within(panel()).findByRole("button", { name: /Run command/ });
  expect(workSteps).toHaveBeenCalledTimes(1);
  // In the chat's own panel it is called by its message.
  expect(
    within(panel()).getByRole("heading", { name: "Run the payment tests" }),
  ).toBeTruthy();

  fireEvent.click(within(panel()).getByRole("button", { name: "Back" }));
  expect(
    within(
      within(panel()).getByRole("region", { name: "Work record" }),
    ).getByRole("button", { name: /Run the payment tests/ }),
  ).toBeTruthy();
});

test("opens a chat's works as rows under it, and a row opens the panel at that work", async () => {
  chat(
    coreOf({
      works: [
        work(),
        work({
          message: "2",
          name: "",
          state: "waiting" as HubWork["state"],
          steps: 0,
        }),
      ],
    }),
  );

  await card();
  const list = screen.getByRole("list", { name: "Chats" });
  const open = await within(list).findByRole("button", {
    name: "Show what ada is doing: 2",
  });
  expect(list.textContent).toContain("Payment tests");
  fireEvent.click(open);
  const rows = within(list).getByRole("list", { name: "Work record" });
  expect(rows.textContent).toContain("Waiting");

  fireEvent.click(within(rows).getByRole("button", { name: /Payment tests/ }));
  await waitFor(() =>
    expect(
      within(panel()).getByRole("heading", { name: "Payment tests" }),
    ).toBeTruthy(),
  );
});

test("says a work is disconnected once its place has not answered for 15 seconds", async () => {
  vi.useFakeTimers({ shouldAdvanceTime: true });
  chat(
    coreOf({
      listBots: async () => {
        throw new Error("unreachable");
      },
    }),
  );
  const region = await card();
  expect(region.textContent).not.toContain("Disconnected");
  await act(() => vi.advanceTimersByTimeAsync(15_000));
  expect(region.textContent).toContain("Disconnected");
});

const botList = (core: Core, chatAt = vi.fn()) =>
  render(
    <BotList
      core={core}
      bots={[{ ...bot(false), name: "noor" }, bot(true)]}
      open={() => {}}
      newBot={() => {}}
      changed={() => {}}
      paused={() => {}}
      chat={chatAt}
    />,
  );

test("says what a bot does in its row, stands it first, and opens its chat at a work", async () => {
  const chatAt = vi.fn();
  botList(
    coreOf({
      works: [
        work(),
        work({
          message: "2",
          name: "Sum the refunds",
          state: "done" as HubWork["state"],
          endedAt: ago(60),
        }),
      ],
    }),
    chatAt,
  );

  await screen.findByText("Payment tests");
  const [, first] = screen.getAllByRole("row");
  expect(first.textContent).toContain("ada");
  fireEvent.click(
    screen.getByRole("button", { name: "Show what ada is doing: 2" }),
  );
  fireEvent.click(screen.getByRole("button", { name: /Sum the refunds/ }));
  expect(chatAt).toHaveBeenCalledWith("ada", "2");
});

test("counts no work in My bots that an old daemon ended", async () => {
  botList(coreOf({ works: [untold(), untold({ message: "2" })] }));
  await screen.findByRole("table");
  await act(() => new Promise((done) => setTimeout(done, 20)));
  expect(
    screen.queryByRole("button", { name: /what ada is doing/ }),
  ).toBeNull();
});

test("reads the works of a list again every 15 seconds, and not while the window is hidden", async () => {
  vi.useFakeTimers({ shouldAdvanceTime: true });
  const works = vi.fn(async () => []);
  botList({ ...coreOf({}), works });
  await waitFor(() => expect(works).toHaveBeenCalledTimes(1));
  await act(() => vi.advanceTimersByTimeAsync(LIST_EVERY - 1_000));
  expect(works).toHaveBeenCalledTimes(1);
  await act(() => vi.advanceTimersByTimeAsync(1_500));
  expect(works).toHaveBeenCalledTimes(2);

  const hidden = vi
    .spyOn(document, "visibilityState", "get")
    .mockReturnValue("hidden");
  await act(() => vi.advanceTimersByTimeAsync(LIST_EVERY * 2));
  expect(works).toHaveBeenCalledTimes(2);
  hidden.mockRestore();
});

test("draws a step in a state the app does not know as running until it ended", () => {
  expect(drawnStep(step({ state: "paused" })).state).toBe("running");
  expect(drawnStep(step({ state: "paused", endedAt: ago(1) })).state).toBe(
    "done",
  );
});

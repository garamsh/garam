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

import { stubLocalStorage } from "@garam/design/testing/storage";

import { Origin } from "../bindings/github.com/garamsh/garam/bot/api/daemon/v1alpha1";
import { App } from "./App";
import {
  Kind as MessageKind,
  State,
} from "../bindings/github.com/garamsh/garam/garam-desktop/internal/message";
import { ItemState, Kind, TaskState } from "./hub";
import { stubAccount } from "./stubAccount";
import { stubLogin } from "./stubLogin";
import { organizationsOf } from "./stubOrganization";
import { stubSettings } from "./stubSettings";
import { stubHub } from "./stubHub";
import { stubOrganization } from "./stubOrganization";
import {
  AdmitOutcome,
  type Bot,
  type Core,
  Fault,
  ListingState,
  type OpenedChat,
  StartOutcome,
} from "./place";

stubLocalStorage();

afterEach(() => {
  cleanup();
  vi.useRealTimers();
  localStorage.clear();
});

const NOW = Date.parse("2026-12-05T14:08:00");
const SINCE = "2026-12-05T14:02:00";

function bot(name: string, over: Partial<Bot> = {}): Bot {
  return {
    name,
    owner: "",
    origin: Origin.OriginFile,
    revision: "",
    role: "",
    stopped: false,
    stopping: false,
    activity: { finished: [] },
    available: { status: "True", reason: "Available", since: SINCE },
    fault: Fault.NoFault,
    ...over,
  };
}

const down = (reason: string) => ({
  status: "False" as const,
  reason,
  since: SINCE,
});

const working = (summary: string) => ({
  current: { summary, startedAt: SINCE },
  finished: [],
});

const coreOf = (listBots: () => Promise<Bot[]>): Core => ({
  ...stubAccount,
  ...stubLogin,
  ...stubSettings,
  ...stubHub,
  ...stubOrganization,
  listBots: async () => ({
    state: ListingState.ListingRead,
    bots: await listBots(),
    detail: "",
    user: "",
    daemonOlder: false,
  }),
  startService: async () => ({ outcome: StartOutcome.Started, detail: "" }),
  admit: async () => ({ outcome: AdmitOutcome.Admitted, detail: "" }),
  onOpenBot: () => () => {},
  onOpenChat: () => () => {},
  onOpenItem: () => () => {},
  copy: async () => {},
  stop: async () => ({ afterCurrentUnsupported: false }),
  start: async () => {},
  restart: async () => {},
  openLink: () => {},
});

// The app opens on the chats or on making the first bot: these tests
// are of the Bots screen.
const toBots = () =>
  fireEvent.click(screen.getByRole("button", { name: "Bots" }));

function show(bots: Bot[]) {
  vi.useFakeTimers({ toFake: ["Date"], now: NOW });
  render(<App core={coreOf(async () => bots)} />);
  toBots();
  return screen.findByRole("heading", { level: 1 });
}

const rows = (label: string) =>
  [...screen.getByRole("list", { name: label }).children].map(
    (row) => row.textContent,
  );

test("says all are fine and gives each bot one state and sentence", async () => {
  const verdict = await show([
    bot("reviewer", { activity: working("Reviewing PR #412") }),
    bot("helper"),
    bot("scribe", { stopped: true, available: down("Stopped") }),
  ]);

  expect(verdict.textContent).toBe("All 3 bots are fine");
  expect(
    screen.getByText("1 working, 1 ready, 1 paused · checked just now"),
  ).toBeDefined();
  expect(screen.queryByRole("heading", { name: "Needs you" })).toBeNull();
  expect(rows("On this PC")).toEqual([
    "reviewerWorking · Reviewing PR #4126 min",
    "helperReady · Waiting for new messages",
    "scribePaused · since 14:02",
  ]);
});

test("puts bots not responding or failed to start under Needs you", async () => {
  const verdict = await show([
    bot("tester", {
      available: down("Unresponsive"),
      fault: Fault.Unresponsive,
      activity: working("the nightly test run"),
    }),
    bot("builder", { available: down("Failed"), fault: Fault.FailedStart }),
    bot("helper"),
  ]);

  expect(verdict.textContent).toBe("2 bots need you");
  expect(
    screen.getByText("The other one is fine · checked just now"),
  ).toBeDefined();
  expect(rows("Needs you")).toEqual([
    "testerNot responding · No word from it since 14:02, during the nightly test run6 min",
    "builderFailed to start · since 14:026 min",
  ]);
  expect(rows("On this PC")).toEqual([
    "helperReady · Waiting for new messages",
  ]);
});

test("does not call a bot fine that is neither working nor ready", async () => {
  const verdict = await show([
    bot("a", { available: down("Starting") }),
    bot("b", { available: down("SomeLaterReason") }),
    bot("c", { stopping: true, activity: working("PR #412") }),
  ]);

  expect(verdict.textContent).toBe("Nothing needs you");
  expect(rows("On this PC")).toEqual([
    "aStarting · Not taking messages yet",
    "bNot ready · since 14:02",
    "cPausing · after the current task (PR #412)6 min",
  ]);
});

test("offers nothing on a row but opening the bot", async () => {
  await show([bot("helper")]);

  const list = within(screen.getByRole("list", { name: "On this PC" }));
  expect(list.getAllByRole("button")).toHaveLength(1);
});

test("says how to get a first bot where the place holds none", async () => {
  const verdict = await show([]);

  expect(verdict.textContent).toBe("No bots on this PC yet");
  expect(
    screen.getByText(
      "Connect this PC to garam, then put a bot on it from garam",
    ),
  ).toBeDefined();
  expect(screen.queryByRole("heading", { level: 2 })).toBeNull();
  expect(screen.queryByRole("list")).toBeNull();
});

test("offers no connect where the daemon knows this PC is connected", async () => {
  render(
    <App core={{ ...coreOf(async () => []), connected: async () => true }} />,
  );
  toBots();

  expect(
    await screen.findByText(
      "This PC is connected. Put a bot on it from garam.",
    ),
  ).toBeDefined();
  expect(screen.queryByRole("button", { name: "Connect this PC" })).toBeNull();
});

test.each([
  ["does not know", async () => false],
  [
    "cannot say",
    async () => {
      throw new Error("the daemon does not answer");
    },
  ],
])(
  "warns against a second connect where the daemon %s",
  async (_, connected) => {
    render(<App core={{ ...coreOf(async () => []), connected }} />);
    toBots();

    expect(
      await screen.findByRole("button", { name: "Connect this PC" }),
    ).toBeDefined();
    expect(
      screen.getByText(
        "Already connected this PC? Don’t connect it again; put a bot on it from garam.",
      ),
    ).toBeDefined();
  },
);

test("says who is signed in and where, in the account menu", async () => {
  const me = async () => ({
    name: "sam",
    orgs: [
      { id: "o1", name: "Acme" },
      { id: "o2", name: "Globex" },
    ],
  });
  render(<App core={{ ...coreOf(async () => []), me }} />);
  toBots();

  fireEvent.keyDown(await screen.findByRole("button", { name: "Account" }), {
    key: "Enter",
  });

  expect((await screen.findByRole("menu")).textContent).toBe(
    "samAcme, GlobexSign out",
  );
});

test("shows a busy placeholder until the core answers", () => {
  render(<App core={coreOf(() => new Promise(() => {}))} />);

  expect(screen.getByRole("status").getAttribute("aria-busy")).toBe("true");
  expect(screen.queryByRole("heading")).toBeNull();
});

test("shows the core's error and reads again on request", async () => {
  const listBots = vi
    .fn<() => Promise<Bot[]>>()
    .mockRejectedValueOnce(new Error("the daemon cannot be reached"))
    .mockResolvedValue([bot("helper")]);
  render(<App core={coreOf(listBots)} />);
  toBots();

  expect((await screen.findByRole("alert")).textContent).toBe(
    "the daemon cannot be reached",
  );
  expect(screen.queryByRole("list")).toBeNull();
  expect(screen.getByRole("navigation", { name: "Main" })).toBeDefined();

  fireEvent.click(screen.getByRole("button", { name: "Try again" }));

  expect(await screen.findByText("helper is fine")).toBeDefined();
  expect(screen.queryByRole("alert")).toBeNull();
});

test("reads again by itself and keeps the last list where that fails", async () => {
  vi.useFakeTimers();
  const listBots = vi
    .fn<() => Promise<Bot[]>>()
    .mockResolvedValueOnce([bot("helper")])
    .mockRejectedValue(new Error("the daemon cannot be reached"));
  render(<App core={coreOf(listBots)} />);
  toBots();
  await act(() => vi.advanceTimersByTimeAsync(0));

  await act(() => vi.advanceTimersByTimeAsync(5_000));

  expect(screen.getByRole("alert").textContent).toBe(
    "Couldn’t check just now: the daemon cannot be reached",
  );
  expect(rows("On this PC")).toEqual([
    "helperReady · Waiting for new messages",
  ]);
  expect(screen.getByText(/last checked at/)).toBeDefined();
});

test("goes back to the chat from its sign-in", async () => {
  render(
    <App core={{ ...coreOf(async () => []), signedIn: async () => false }} />,
  );

  fireEvent.click(screen.getByRole("button", { name: "Chat" }));
  fireEvent.click(await screen.findByRole("button", { name: "Sign in" }));
  fireEvent.click(screen.getByRole("button", { name: "Not now" }));

  expect(await screen.findByRole("button", { name: "New bot" })).toBeDefined();
});

test("opens the chat with no account, where this PC holds no bot", async () => {
  render(
    <App core={{ ...coreOf(async () => []), signedIn: async () => false }} />,
  );

  // The first bot is made here: it needs no account.
  await screen.findByText("Make your personal assistant");
  fireEvent.click(screen.getByRole("button", { name: "Chat" }));

  expect(await screen.findByRole("button", { name: "New bot" })).toBeDefined();

  fireEvent.click(screen.getByRole("button", { name: "Inbox" }));
  expect(await screen.findByRole("heading", { name: "Inbox" })).toBeDefined();

  fireEvent.click(screen.getByRole("button", { name: "Settings" }));
  fireEvent.click(screen.getByRole("button", { name: "Bot-to-bot limits" }));
  expect(
    await screen.findByLabelText("Bots may message each other"),
  ).toBeDefined();
});

test("carries no bot's failure to the next bot opened", async () => {
  let openBot: (name: string) => void = () => {};
  const paused = (name: string) => bot(name, { stopped: true });
  render(
    <App
      core={{
        ...coreOf(async () => [paused("first"), paused("second")]),
        onOpenBot: (open) => {
          openBot = open;
          return () => {};
        },
        start: async () => {
          throw new Error("no room");
        },
      }}
    />,
  );
  await toBots();
  fireEvent.click(await screen.findByRole("button", { name: /^first/ }));
  fireEvent.click(screen.getByRole("button", { name: "Resume" }));
  expect((await screen.findByRole("alert")).textContent).toBe("no room");

  act(() => openBot("second"));

  expect(screen.getByRole("heading", { level: 1 }).textContent).toBe("second");
  expect(screen.queryByRole("alert")).toBeNull();
});

// A core holding one item that waits, whose notification click is
// open(item).
function coreWithAHandOff() {
  const launch = {
    id: "i1",
    product: "p1",
    process: "a",
    parent: "",
    title: "Launch",
    content: "",
    state: ItemState.StateOpen,
    subItems: null,
    changedAt: "2026-12-11T10:00:00Z",
  };
  const clicked = { open: (_: string) => {} };
  const core = {
    ...coreOf(async () => []),
    ...organizationsOf([{ id: "o1", name: "Acme" }], "o1"),
    onOpenItem: (open: (item: string) => void) => {
      clicked.open = open;
      return () => {};
    },
    product: async () => ({
      product: { id: "p1", name: "Website", manager: "owner" },
      processes: [
        { id: "a", product: "p1", name: "Draft", owner: "owner", next: null },
      ],
    }),
    items: async () => [launch],
    item: async () => ({ item: launch, moves: [] }),
  };
  return { core, clicked };
}

const mainNav = () => screen.getByRole("navigation", { name: "Main" });

async function chooseOrganization(from: string, to: string) {
  fireEvent.keyDown(
    screen.getByRole("button", { name: `Organization: ${from}` }),
    { key: "Enter" },
  );
  fireEvent.click(await screen.findByRole("menuitem", { name: to }));
  await screen.findByRole("button", { name: `Organization: ${to}` });
}

const itemShown = () =>
  screen.findByRole("heading", { level: 1, name: "Launch" });

test.each([
  ["with the organization chosen", false],
  ["from This PC only", true],
])("opens the item a clicked hand-off names, %s", async (_, thisPcOnly) => {
  const { core, clicked } = coreWithAHandOff();
  render(<App core={core} />);
  await within(mainNav()).findByLabelText("1 waiting for you");
  if (thisPcOnly) {
    await chooseOrganization("Acme", "This PC only");
    expect(
      within(mainNav()).queryByRole("button", { name: /^Store/ }),
    ).toBeNull();
  }

  act(() => clicked.open("i1"));

  expect(await itemShown()).toBeDefined();
  expect(screen.getByText("In Draft of Website")).toBeDefined();
  expect(
    within(mainNav())
      .getByRole("button", { name: /^Store/ })
      .getAttribute("aria-current"),
  ).toBe("page");
});

test("opens a hand-off clicked before the core says which organization it works in", async () => {
  const { core, clicked } = coreWithAHandOff();
  const joined = organizationsOf([{ id: "o1", name: "Acme" }], "");
  let answer: () => void = () => {};
  const read = new Promise<void>((resolve) => (answer = resolve));
  render(
    <App
      core={{
        ...core,
        ...joined,
        organizations: () => read.then(joined.organizations),
      }}
    />,
  );
  await within(mainNav()).findByRole("button", { name: "Settings" });

  act(() => clicked.open("i1"));
  await act(async () => answer());

  expect(await itemShown()).toBeDefined();
});

test("does not go back to the Store when an organization is chosen again", async () => {
  const { core, clicked } = coreWithAHandOff();
  render(<App core={core} />);
  await within(mainNav()).findByLabelText("1 waiting for you");
  act(() => clicked.open("i1"));
  await itemShown();

  await chooseOrganization("Acme", "This PC only");
  await chooseOrganization("This PC only", "Acme");

  expect(
    within(mainNav())
      .getByRole("button", { name: "Bots" })
      .getAttribute("aria-current"),
  ).toBe("page");
  expect(screen.queryByRole("heading", { name: "Launch" })).toBeNull();
});

test("opens the chat a clicked chat names at its message, from any screen", async () => {
  let openChat: (chat: OpenedChat) => void = () => {};
  const said = (id: string, sender: string, body: string) => ({
    id,
    kind: MessageKind.KindChat,
    sender,
    recipient: sender === "ada" ? "owner" : "ada",
    group: "",
    body,
    repliedTo: "",
    sentAt: "2026-12-11T10:00:00Z",
    state: State.StateSent,
    task: TaskState.$zero,
  });
  const conversation = vi.fn(async () => [
    said("m1", "owner", "Plan the launch"),
    said("m2", "ada", "Here is the plan"),
  ]);
  render(
    <App
      core={{
        ...coreOf(async () => []),
        participants: async () => [
          {
            id: "ada",
            kind: Kind.KindBot,
            name: "Ada",
            role: "",
            soul: "",
            look: "",
          },
        ],
        conversation,
        onOpenChat: (open) => {
          openChat = open;
          return () => {};
        },
      }}
    />,
  );
  const nav = screen.getByRole("navigation", { name: "Main" });
  fireEvent.click(within(nav).getByRole("button", { name: "Inbox" }));
  await screen.findByRole("heading", { name: "Inbox" });

  act(() => openChat({ participant: "ada", message: "m2" }));

  expect(
    (await screen.findByRole("heading", { level: 1, name: "Ada" })).textContent,
  ).toBe("Ada");
  // The read is an effect, which may run after the heading shows.
  await waitFor(() => expect(conversation).toHaveBeenCalledWith("ada"));
  expect(
    within(nav)
      .getByRole("button", { name: "Chat" })
      .getAttribute("aria-current"),
  ).toBe("page");
  expect(
    (await screen.findByText("Here is the plan"))
      .closest("li")
      ?.getAttribute("aria-current"),
  ).toBe("true");
  expect(
    screen
      .getByText("Plan the launch")
      .closest("li")
      ?.getAttribute("aria-current"),
  ).toBeNull();
});

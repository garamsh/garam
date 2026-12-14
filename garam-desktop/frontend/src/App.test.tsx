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
import { Kind, TaskState } from "./hub";
import { stubAccount } from "./stubAccount";
import { stubLogin } from "./stubLogin";
import { toMenu } from "./shellTesting";
import { organizationsOf } from "./stubOrganization";
import { stubCowork } from "./stubCowork";
import { stubSettings } from "./stubSettings";
import { stubHub } from "./stubHub";
import { stubCluster } from "./stubCluster";
import { stubOrganization } from "./stubOrganization";
import { stubRegisteredBots } from "./stubRegisteredBots";
import { stubWorkspace } from "./workspaceKind";
import {
  AdmitOutcome,
  DeveloperOutcome,
  EngineLoginOutcome,
  type Bot,
  type Core,
  Fault,
  ListingState,
  MemoryState,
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
  ...stubWorkspace,
  ...stubOrganization,
  ...stubCowork,
  ...stubRegisteredBots,
  ...stubCluster,
  listBots: async () => ({
    state: ListingState.ListingRead,
    bots: await listBots(),
    detail: "",
    user: "",
    daemonOlder: false,
  }),
  daemonStatus: async () => ({
    state: ListingState.ListingRead,
    status: {
      version: "0.1.0",
      kind: "pc",
      providers: [],
      developerModeKnown: true,
      developerMode: false,
    },
    detail: "",
    user: "",
    daemonOlder: false,
  }),
  startService: async () => ({ outcome: StartOutcome.Started, detail: "" }),
  admit: async () => ({ outcome: AdmitOutcome.Admitted, detail: "" }),
  importEngineLogin: async () => ({
    outcome: EngineLoginOutcome.EngineLoginImported,
    detail: "",
  }),
  setDeveloperMode: async () => ({
    outcome: DeveloperOutcome.DeveloperChanged,
    detail: "",
  }),
  onOpenBot: () => () => {},
  onAccessNotice: () => () => {},
  onRegistrationEnded: () => () => {},
  accessTrouble: async () => [],
  onOpenChat: () => () => {},
  onOpenItem: () => () => {},
  copy: async () => {},
  stop: async () => ({ afterCurrentUnsupported: false }),
  start: async () => {},
  restart: async () => {},
  deleteBot: async () => ({ deleted: true, afterCurrentUnsupported: false }),
  memory: async () => ({ state: MemoryState.MemoryRead, lines: [], files: [] }),
  forgetMemory: async () => ({ state: MemoryState.MemoryDone }),
  openLink: () => {},
});

// The app opens on the chats or on making the first bot: these tests
// are of the Bots screen.
const toBots = () => toMenu("Bots");

function show(bots: Bot[]) {
  vi.useFakeTimers({ toFake: ["Date"], now: NOW });
  render(<App core={coreOf(async () => bots)} />);
  toBots();
  return screen.findByRole("heading", { level: 1 });
}

const rows = () =>
  [
    ...within(screen.getByRole("navigation", { name: "Bots" })).getByRole(
      "list",
    ).children,
  ].map((row) => row.textContent);

test("lists a bot left on the default cluster that this PC no longer holds", async () => {
  vi.useFakeTimers({ toFake: ["Date"], now: NOW });
  render(
    <App
      core={{
        ...coreOf(async () => [bot("helper")]),
        clusterBots: async () => [
          { name: "helper", generation: 1 },
          { name: "gone", generation: 2 },
        ],
      }}
    />,
  );
  toBots();

  expect(
    await screen.findByText(/gone is declared on the default cluster/),
  ).toBeTruthy();
  expect(
    screen.queryByText(/helper is declared on the default cluster/),
  ).toBeNull();
});

test("lists each bot with one state word", async () => {
  await show([
    bot("reviewer", { role: "Code review", activity: working("PR #412") }),
    bot("helper"),
    bot("scribe", { stopped: true, available: down("Stopped") }),
  ]);

  expect(rows()).toEqual(["reviewerWorking", "helperReady", "scribePaused"]);
});

test("words a bot not responding or failed to start in its row", async () => {
  await show([
    bot("tester", {
      available: down("Unresponsive"),
      fault: Fault.Unresponsive,
      activity: working("the nightly test run"),
    }),
    bot("builder", { available: down("Failed"), fault: Fault.FailedStart }),
    bot("helper"),
  ]);

  expect(rows()).toEqual([
    "testerNot responding",
    "builderFailed to start",
    "helperReady",
  ]);
});

test("does not call a bot ready that is not", async () => {
  await show([
    bot("a", { available: down("Starting") }),
    bot("b", { available: down("SomeLaterReason") }),
    bot("c", { stopping: true, activity: working("PR #412") }),
  ]);

  expect(rows()).toEqual(["aStarting", "bNot ready", "cPausing"]);
});

test("opens the first bot, and another on a click", async () => {
  await show([bot("helper"), bot("reviewer")]);

  expect(
    (await screen.findByRole("heading", { level: 1, name: "helper" }))
      .textContent,
  ).toBe("helper");
  fireEvent.click(screen.getByRole("button", { name: /^reviewer/ }));
  expect(
    await screen.findByRole("heading", { level: 1, name: "reviewer" }),
  ).toBeDefined();
});

test("says how to get a first bot where the place holds none", async () => {
  const verdict = await show([]);

  expect(verdict.textContent).toBe("No bots on this PC yet");
  expect(
    screen.getByText(
      "Connect this PC to garam, then put a bot on it from garam",
    ),
  ).toBeDefined();
  const main = within(screen.getByRole("main"));
  expect(main.queryByRole("heading", { level: 2 })).toBeNull();
  expect(main.queryByRole("list")).toBeNull();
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
  expect(within(screen.getByRole("main")).queryByRole("heading")).toBeNull();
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
  expect(within(screen.getByRole("main")).queryByRole("list")).toBeNull();
  expect(screen.getByRole("navigation", { name: "Main" })).toBeDefined();

  fireEvent.click(screen.getByRole("button", { name: "Try again" }));

  expect(
    await screen.findByRole("heading", { level: 1, name: "helper" }),
  ).toBeDefined();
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
  expect(rows()).toEqual(["helperReady"]);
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
  toMenu("Chat");

  expect(await screen.findByRole("button", { name: "New bot" })).toBeDefined();

  toMenu("Inbox");
  expect(await screen.findByRole("list", { name: "Messages" })).toBeDefined();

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

// A core whose organization has a product with one open item, whose
// notification click is open(item).
function coreWithAHandOff() {
  const product = {
    id: "p1",
    org: "acme",
    name: "Website",
    manager: "grn:root/iam/user/sam",
    promotion: {
      title: "",
      summary: "",
      introduction: "",
      hasImage: false,
      kind: "other",
      durationHours: 0,
    },
    published: false,
    processes: 1,
    openItems: 1,
    createdAt: "2026-12-11T10:00:00Z",
  };
  const clicked = { open: (_: string) => {} };
  const core = {
    ...coreOf(async () => []),
    ...organizationsOf([{ id: "o1", name: "Acme" }], "o1"),
    onOpenItem: (open: (item: string) => void) => {
      clicked.open = open;
      return () => {};
    },
    orgProducts: async () => [product],
    productBoard: async () => ({ product, processes: [], items: [] }),
    receivedOrders: async () => [],
  };
  return { core, clicked };
}

const mainNav = () => screen.getByRole("navigation", { name: "Main" });

// Chooses a space on the rail; This PC only is the person's own.
async function chooseSpace(to: string) {
  const name = to === "This PC only" ? "You" : to;
  fireEvent.click(within(mainNav()).getByRole("button", { name }));
  await vi.waitFor(() =>
    expect(
      within(mainNav())
        .getByRole("button", { name })
        .getAttribute("aria-current"),
    ).toBe("true"),
  );
}

// Waits for what waits in the Store to show beside Products in the
// column's menu, which the column goes back to.
const waitingInMenu = () =>
  vi.waitFor(() => {
    const back = screen.queryByRole("button", {
      name: /^Back to the .* menu$/,
    });
    if (back) fireEvent.click(back);
    expect(screen.getByLabelText("1 waiting for you")).toBeDefined();
  });

const productsShown = () =>
  screen.findByRole("heading", { level: 1, name: "Products" });

test.each([
  ["with the organization chosen", false],
  ["from This PC only", true],
])(
  "opens the organization's Products when a clicked hand-off names an item, %s",
  async (_, thisPcOnly) => {
    const { core, clicked } = coreWithAHandOff();
    render(<App core={core} />);
    await waitingInMenu();
    if (thisPcOnly) {
      await chooseSpace("This PC only");
    }

    act(() => clicked.open("i1"));

    expect(await productsShown()).toBeDefined();
    expect(
      await screen.findByRole("heading", { level: 2, name: "Website" }),
    ).toBeDefined();
    // The products are the organization's, so its space is shown.
    await vi.waitFor(() =>
      expect(
        within(mainNav())
          .getByRole("button", { name: "Acme" })
          .getAttribute("aria-current"),
      ).toBe("true"),
    );
  },
);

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

  expect(await productsShown()).toBeDefined();
});

test("does not go back to the Store when an organization is chosen again", async () => {
  const { core, clicked } = coreWithAHandOff();
  render(<App core={core} />);
  await waitingInMenu();
  act(() => clicked.open("i1"));
  await productsShown();

  await chooseSpace("This PC only");
  await chooseSpace("Acme");

  expect(
    within(screen.getByRole("list", { name: "Acme menu" }))
      .getByRole("button", { name: "Cowork" })
      .getAttribute("aria-current"),
  ).toBe("page");
  expect(
    screen.queryByRole("heading", { level: 1, name: "Products" }),
  ).toBeNull();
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
  toMenu("Inbox");
  await screen.findByRole("list", { name: "Messages" });

  act(() => openChat({ participant: "ada", message: "m2" }));

  expect(
    (await screen.findByRole("heading", { level: 1, name: "Ada" })).textContent,
  ).toBe("Ada");
  // The read is an effect, which may run after the heading shows.
  await waitFor(() => expect(conversation).toHaveBeenCalledWith("ada"));
  expect(
    screen.getByRole("tab", { name: /Chat/ }).getAttribute("aria-selected"),
  ).toBe("true");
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

test("a registration that ended tells the owner the bot was removed and what it built is the organization's", async () => {
  let ended: (r: { organization: string; name: string }) => void = () => {};
  render(
    <App
      core={{
        ...coreOf(async () => []),
        connected: async () => true,
        onRegistrationEnded: (told) => {
          ended = told;
          return () => {};
        },
      }}
    />,
  );
  await waitFor(() => expect(screen.queryByRole("status")).toBeNull());

  act(() => ended({ organization: "Acme", name: "Scout" }));

  const notice = await screen.findByRole("status");
  expect(notice.textContent).toContain("Acme ended the registration of Scout");
  expect(notice.textContent).toContain("belongs to Acme");
  fireEvent.click(within(notice).getByRole("button", { name: "Dismiss" }));
  expect(screen.queryByText(/ended the registration/)).toBeNull();
});

test("a registered bot whose organization is not told who opened it shows on the screen", async () => {
  render(
    <App
      core={{
        ...coreOf(async () => []),
        connected: async () => true,
        accessTrouble: async () => [
          {
            organization: "Acme",
            name: "Scout",
            failures: 3,
            full: false,
            error: "garam.sh does not answer",
          },
        ],
      }}
    />,
  );

  const alert = await screen.findByText(
    /Acme has not been told who opened Scout/,
  );
  expect(alert.textContent).toContain("failed 3 times");
  expect(alert.textContent).toContain("garam.sh does not answer");
});

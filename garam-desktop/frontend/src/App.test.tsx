import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import {
  type Link,
  LinkScreen,
} from "../bindings/github.com/garamsh/garam/garam-desktop/internal/app";
import { afterEach, expect, test, vi } from "vitest";

import { stubLocalStorage } from "@garam/design/testing/storage";

import { Origin } from "../bindings/github.com/garamsh/garam/bot/api/daemon/v1alpha1";
import { App } from "./App";
import { SHOW_BOT } from "./chat/cardsPort";
import {
  Kind as MessageKind,
  State,
} from "../bindings/github.com/garamsh/garam/garam-desktop/internal/message";
import { Kind, TaskState } from "./core/hub";
import { stubAccount } from "./testing/stubAccount";
import { stubLogin } from "./testing/stubLogin";
import { toMenu, spaceMenu } from "./testing/shellTesting";
import { stubCowork } from "./testing/stubCowork";
import { stubSettings } from "./testing/stubSettings";
import { stubHub } from "./testing/stubHub";
import { organizationsOf, stubOrganization } from "./testing/stubOrganization";
import { stubRegisteredBots } from "./testing/stubRegisteredBots";
import { stubWorkspace } from "./bots/workspaceKind";
import {
  AdmitOutcome,
  type Bot,
  type Core,
  Fault,
  ListingState,
  MemoryState,
  type OpenedChat,
  StartOutcome,
  DeleteStep,
} from "./core/place";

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
    harness: "claude-code",
    model: "",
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

// The core of a PC that joined Acme and works in no organization.
const joinedAcme = {
  organizations: async () => ({
    ...(await stubOrganization.organizations()),
    joined: [
      {
        id: "acme-id",
        name: "Acme",
        joinedAt: "2026-12-11T10:00:00Z",
        registered: [],
      },
    ],
  }),
};

const coreOf = (listBots: () => Promise<Bot[]>): Core => ({
  ...stubAccount,
  ...stubLogin,
  ...stubSettings,
  ...stubHub,
  ...stubWorkspace,
  ...stubOrganization,
  ...stubCowork,
  ...stubRegisteredBots,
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
  moveSystemState: async () => ({
    outcome: StartOutcome.Started,
    detail: "",
  }),
  startLeavingSystemState: async () => ({
    outcome: StartOutcome.Started,
    detail: "",
  }),
  admit: async () => ({ outcome: AdmitOutcome.Admitted, detail: "" }),
  setBotsMemory: async () => {},
  onOpenBot: () => () => {},
  onWalk: () => () => {},
  onAccessNotice: () => () => {},
  onRegistrationEnded: () => () => {},
  accessTrouble: async () => [],
  onOpenChat: () => () => {},
  onLinkOpened: () => () => {},
  takeLink: async () => null,
  copy: async () => {},
  stop: async () => ({ afterCurrentUnsupported: false }),
  start: async () => ({ notReconnected: false }),
  restart: async () => {},
  deleteBot: async () => ({
    deleted: true,
    afterCurrentUnsupported: false,
    trashUnavailable: false,
    left: DeleteStep.$zero,
    mounted: false,
    kept: { keptBy: "", missing: "", retries: false, botRemoved: false },
  }),
  openBotFolders: async () => {},
  leftFolders: async () => [],
  checkDelete: async () => ({
    tooOld: false,
    trashUnavailable: false,
    mounted: false,
  }),
  leftFolderSize: async () => 0,
  removeLeftFolders: async () => ({
    trashUnavailable: false,
    mounted: false,
  }),
  memory: async () => ({ state: MemoryState.MemoryRead, lines: [], files: [] }),
  forgetMemory: async () => ({ state: MemoryState.MemoryDone }),
  screenTargets: async () => [],
  takeOver: async () => {},
  handBack: async () => {},
  screenInput: async () => {},
  clearProfile: async () => {},
  screenActivity: async () => [],
  stopScreens: async () => {},
  watchScreen: async () => () => {},
  openLink: () => {},
});

// The app opens on the chats or on making the first bot: these tests
// are of the Bots screen.
const toBots = () => toMenu("My bots");

function show(bots: Bot[]) {
  vi.useFakeTimers({ toFake: ["Date"], now: NOW });
  render(<App core={coreOf(async () => bots)} />);
  toBots();
  return screen.findByRole("heading", { level: 1 });
}

const pick = (name: RegExp) =>
  within(screen.getByRole("table")).getByRole("button", {
    name,
  });

// Each bot's name and state, as the table says them.
const rows = () =>
  within(screen.getByRole("table"))
    .getAllByRole("row")
    .slice(1)
    .map((row) => {
      const [, name, state] = within(row).getAllByRole("cell");
      return `${name.textContent}${state.textContent}`;
    });

test("lists each bot with one state word", async () => {
  await show([
    bot("reviewer", { role: "Code review", activity: working("PR #412") }),
    bot("helper"),
    bot("scribe", { stopped: true, available: down("Stopped") }),
  ]);

  expect(rows()).toEqual(["reviewerWorking", "helperOnline", "scribePaused"]);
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
    "helperOnline",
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

test("opens a bot's profile on a click, and another on the next", async () => {
  await show([bot("helper"), bot("reviewer")]);

  const opened = (name: string) =>
    screen.getByRole("heading", { level: 1, name });
  fireEvent.click(pick(/^helper/));
  expect(opened("helper")).toBeDefined();
  fireEvent.click(
    within(screen.getByRole("navigation", { name: "breadcrumb" })).getByRole(
      "button",
      { name: "My bots" },
    ),
  );
  fireEvent.click(pick(/^reviewer/));
  expect(opened("reviewer")).toBeDefined();
});

test("a card's Open settings opens the bot's connector settings", async () => {
  show([bot("helper")]);
  await screen.findByText("helper");

  act(() => {
    dispatchEvent(new CustomEvent(SHOW_BOT, { detail: "helper" }));
  });

  // By its words: a role query over the whole app takes seconds.
  await waitFor(() => {
    const section = screen.getByText("Connectors").closest("button");
    expect(section?.ariaExpanded).toBe("true");
    // The tab that holds it is the one shown.
    expect(section?.closest<HTMLElement>("[role=tabpanel]")?.hidden).toBe(
      false,
    );
  });
});

test("says how to get a first bot where the place holds none", async () => {
  const title = await show([]);

  expect(title.textContent).toBe("My bots0");
  expect(screen.getByText("No bots on this PC yet")).toBeDefined();
  expect(
    within(screen.getByRole("main")).getByRole("button", { name: "New bot" }),
  ).toBeDefined();
  expect(screen.queryByRole("button", { name: "Connect this PC" })).toBeNull();
  const main = within(screen.getByRole("main"));
  expect(main.queryByRole("heading", { level: 2 })).toBeNull();
  expect(main.queryByRole("list")).toBeNull();
});

test("says who is signed in and where, in the account menu", async () => {
  const me = async () => ({
    id: "grn:user:sam",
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
    "samAcme, GlobexStoreSign out",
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
  expect(screen.getByRole("navigation", { name: "Menu" })).toBeDefined();

  fireEvent.click(screen.getByRole("button", { name: "Try again" }));

  await waitFor(() => expect(rows()).toEqual(["helperOnline"]));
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
  expect(rows()).toEqual(["helperOnline"]);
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

test("signing out without reaching garam says so on the profile", async () => {
  const signOut = vi.fn(async () => ({ revoked: false }));
  render(<App core={{ ...coreOf(async () => []), signOut }} />);

  fireEvent.click(await screen.findByRole("button", { name: "Settings" }));
  fireEvent.click(await screen.findByRole("button", { name: "Sign out" }));

  await screen.findByText(/garam wasn’t reached/);
  expect(signOut).toHaveBeenCalledOnce();
});

test("deleting the account opens the page of garam that does it, in the browser", async () => {
  const openLink = vi.fn();
  const web = async () => "https://garam.example";
  render(<App core={{ ...coreOf(async () => []), web, openLink }} />);

  fireEvent.click(await screen.findByRole("button", { name: "Settings" }));
  fireEvent.click(
    await screen.findByRole("button", { name: "Delete account" }),
  );

  await waitFor(() =>
    expect(openLink).toHaveBeenCalledExactlyOnceWith(
      "https://garam.example/console/sessions?account=grn%3Auser%3Asam",
    ),
  );
});

test("opens the chat with no account, where this PC holds no bot", async () => {
  render(
    <App core={{ ...coreOf(async () => []), signedIn: async () => false }} />,
  );

  // The first bot is made here: it needs no account.
  await screen.findByText("Name your first bot");
  toMenu("Chat");

  expect(await screen.findByRole("button", { name: "New bot" })).toBeDefined();

  toMenu("Inbox");
  expect(await screen.findByRole("region", { name: "Inbox" })).toBeDefined();

  fireEvent.click(screen.getByRole("button", { name: "Settings" }));
  fireEvent.click(screen.getByRole("button", { name: "This computer" }));
  expect(
    await screen.findByLabelText("Messages a sender may send in an hour"),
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
  fireEvent.click(
    await within(await screen.findByRole("table")).findByRole("button", {
      name: /^first/,
    }),
  );
  fireEvent.mouseDown(screen.getByRole("tab", { name: "Settings" }));
  fireEvent.click(screen.getByRole("button", { name: "Pause or remove" }));
  fireEvent.click(screen.getByRole("button", { name: "Resume" }));
  fireEvent.mouseDown(screen.getByRole("tab", { name: "Doing" }));
  expect((await screen.findByRole("alert")).textContent).toBe("no room");

  act(() => openBot("second"));

  expect(
    screen.getByRole("heading", { level: 1, name: "second" }),
  ).toBeDefined();
  expect(screen.queryByRole("alert")).toBeNull();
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
    Card: "",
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
  await screen.findByRole("region", { name: "Inbox" });

  act(() => openChat({ participant: "ada", message: "m2" }));

  expect(
    (await screen.findByRole("heading", { level: 1, name: "Ada" })).textContent,
  ).toBe("Ada");
  // The read is an effect, which may run after the heading shows.
  await waitFor(() => expect(conversation).toHaveBeenCalledWith("ada"));
  expect(
    within(spaceMenu())
      .getByRole("button", { name: /^Chat/, current: "page" })
      .hasAttribute("data-row"),
  ).toBe(true);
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

test("a registration that ended tells the owner the bot stays on this PC", async () => {
  let ended: (r: { organization: string; name: string }) => void = () => {};
  render(
    <App
      core={{
        ...coreOf(async () => []),
        ...joinedAcme,
        onRegistrationEnded: (told) => {
          ended = told;
          return () => {};
        },
      }}
    />,
  );
  await waitFor(() => expect(screen.queryByRole("status")).toBeNull());

  act(() => ended({ organization: "acme-id", name: "Scout" }));

  const notice = await screen.findByRole("status");
  expect(notice.textContent).toContain("Scout’s connection to Acme has ended");
  expect(notice.textContent).toContain("stay on this PC");
  fireEvent.click(within(notice).getByRole("button", { name: "Dismiss" }));
  expect(screen.queryByText(/connection to Acme has ended/)).toBeNull();
});

test("a registered bot whose organization is not told who opened it shows on the screen", async () => {
  render(
    <App
      core={{
        ...coreOf(async () => []),
        ...joinedAcme,
        accessTrouble: async () => [
          {
            organization: "acme-id",
            name: "Scout",
            failures: 3,
            full: false,
            error: "garam.sh does not answer",
          },
        ],
      }}
    />,
  );

  const alert = await screen.findByText(/Acme can’t see yet who opened Scout/);
  const notice = alert.closest("[role=alert]")!;
  const details = within(notice as HTMLElement).getByText("Details");
  expect(details.closest("details")!.open).toBe(false);
  expect(details.closest("details")!.textContent).toContain(
    "Sending failed 3 times in a row",
  );
  expect(notice.textContent).not.toContain("does not answer");
});

// A prompt dismissed at start leaves no answer on who is signed in, and
// a keyring locked while the app runs leaves a stale one.
test("a locked keyring is said where the account is, with its unlock", async () => {
  let locked = true;
  const unlockKeyring = vi.fn(async () => {
    locked = false;
  });
  render(
    <App
      core={{
        ...coreOf(async () => []),
        signedIn: async () => {
          if (locked) throw new Error("locked");
          return true;
        },
        keyringLocked: async () => locked,
        unlockKeyring,
      }}
    />,
  );

  fireEvent.click(
    await screen.findByRole("button", { name: "Unlock keyring" }),
  );

  await waitFor(() =>
    expect(screen.queryByRole("button", { name: "Unlock keyring" })).toBeNull(),
  );
  expect(unlockKeyring).toHaveBeenCalledOnce();
});

test("leaving a settings screen with text nothing has sent asks first", async () => {
  render(<App core={coreOf(async () => [])} />);
  fireEvent.click(await screen.findByRole("button", { name: "Settings" }));
  fireEvent.click(await screen.findByRole("button", { name: "Connectors" }));
  fireEvent.click(
    await screen.findByRole("button", {
      name: "Advanced: add an MCP server by hand",
    }),
  );
  const name = screen.getByLabelText("Name") as HTMLInputElement;
  fireEvent.change(name, { target: { value: "Tickets" } });

  fireEvent.click(screen.getByRole("button", { name: "Notifications" }));
  const asked = await screen.findByRole("alertdialog");
  fireEvent.click(within(asked).getByRole("button", { name: "Cancel" }));
  expect(name.value).toBe("Tickets");

  fireEvent.click(screen.getByRole("button", { name: "Notifications" }));
  fireEvent.click(
    within(await screen.findByRole("alertdialog")).getByRole("button", {
      name: "Discard and leave",
    }),
  );
  expect(
    await screen.findByRole("heading", { level: 1, name: "Notifications" }),
  ).toBeDefined();
});

// The menu of a person with this answer for their role in "a/b".
function inOrganization(organizationRole: () => Promise<string>) {
  const openLink = vi.fn();
  render(
    <App
      core={{
        ...coreOf(async () => []),
        ...organizationsOf([{ id: "a/b", name: "Acme" }], "a/b"),
        organizationRole,
        web: async () => "https://garam.example",
        openLink,
      }}
    />,
  );
  return openLink;
}

const consoleRow = { name: "Garam Console" };

test.each(["owner", "admin"])(
  "offers the console to an %s and opens it in the browser",
  async (role) => {
    const openLink = inOrganization(async () => role);

    fireEvent.click(await screen.findByRole("button", consoleRow));

    await waitFor(() =>
      expect(openLink).toHaveBeenCalledExactlyOnceWith(
        "https://garam.example/console/orgs/a%2Fb",
      ),
    );
  },
);

test.each([
  ["a member", async () => "member"],
  ["a person whose role could not be read", async () => Promise.reject()],
  ["a person garam has not answered for", () => new Promise<string>(() => {})],
])("offers no console to %s", async (_, organizationRole) => {
  inOrganization(organizationRole);

  await screen.findByRole("button", { name: "Settings" });
  await screen.findByRole("button", { name: /Acme/ });
  await act(async () => {});
  expect(screen.queryByRole("button", consoleRow)).toBeNull();
});

// jsdom has none, and a row looked for is scrolled to.
Element.prototype.scrollIntoView ??= () => {};

// An address that names a seat request of Acme's.
const seatLink: Link = {
  screen: LinkScreen.LinkSeat,
  organization: "acme",
  request: "r1",
};

test("a garam address opens the Inbox, launched with one or running", async () => {
  const link = seatLink;
  for (const launched of [true, false]) {
    let opened = () => {};
    let pending: Link | null = launched ? link : null;
    render(
      <App
        core={{
          ...coreOf(async () => [bot("ada")]),
          onLinkOpened: (open) => {
            opened = open;
            return () => {};
          },
          takeLink: async () => {
            const taken = pending;
            pending = null;
            return taken;
          },
        }}
      />,
    );
    if (!launched) {
      await waitFor(() =>
        expect(
          within(spaceMenu()).queryByRole("button", {
            name: /^Inbox/,
            current: "page",
          }),
        ).toBeNull(),
      );
      pending = link;
      act(() => opened());
    }

    await waitFor(() =>
      expect(
        within(spaceMenu()).getByRole("button", {
          name: /^Inbox/,
          current: "page",
        }),
      ).toBeTruthy(),
    );
    cleanup();
  }
});

test("a garam address that came before the sign-in was read selects its request", async () => {
  let signedIn = () => {};
  const read = new Promise<boolean>((done) => {
    signedIn = () => done(true);
  });
  let pending: Link | null = { ...seatLink, organization: "o1" };
  const base = coreOf(async () => [bot("ada")]);
  render(
    <App
      core={{
        ...base,
        signedIn: () => read,
        organizations: async () => ({
          ...(await base.organizations()),
          joined: [{ id: "o1", name: "Acme" } as never],
        }),
        seats: async () => [
          {
            organization: "o1",
            id: "s1",
            state: "asked",
            request: {
              id: "r1",
              byOrganization: true,
              version: 1,
              at: "2026-12-21T09:00:00Z",
            },
            terms: {
              version: 1,
              name: "Support",
              job: "",
              instructions: "Answer the mail.",
              at: "2026-12-20T09:00:00Z",
            },
          } as never,
        ],
        takeLink: async () => {
          const taken = pending;
          pending = null;
          return taken;
        },
      }}
    />,
  );
  await waitFor(() => expect(pending).toBeNull());

  await act(async () => signedIn());

  expect(await screen.findByText("Answer the mail.")).toBeTruthy();
});

test.each([
  ["of the person's", "acme", true],
  ["of nobody's here", "other", false],
])(
  "a Slack address opens Connectors, at the row of an organization %s",
  async (_, organization, found) => {
    let pending: Link | null = {
      screen: LinkScreen.LinkSlack,
      organization,
      request: "",
    };
    const ended: string[] = [];
    render(
      <App
        core={{
          ...coreOf(async () => [bot("ada")]),
          signedIn: async () => true,
          me: async () => ({
            id: "grn:user:sam",
            name: "Sam",
            orgs: [{ id: "acme", name: "Acme" }],
          }),
          slackLink: async () => ({
            connected: true,
            linked: false,
            name: "",
            try: null,
          }),
          endSlackLink: async (org) => void ended.push(org),
          openLink: (url) => void ended.push(url),
          takeLink: async () => {
            const taken = pending;
            pending = null;
            return taken;
          },
        }}
      />,
    );

    const row = await screen.findByRole("article", { name: "Slack of Acme" });
    await waitFor(() =>
      expect(row.contains(document.activeElement)).toBe(found),
    );
    // It moves the screen and begins nothing.
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(ended).toEqual([]);
  },
);

test("a garam address leaves a sign-in as it is until it is put away", async () => {
  let opened = () => {};
  let pending: Link | null = null;
  render(
    <App
      core={{
        ...coreOf(async () => []),
        signedIn: async () => false,
        onLinkOpened: (open) => {
          opened = open;
          return () => {};
        },
        takeLink: async () => {
          const taken = pending;
          pending = null;
          return taken;
        },
      }}
    />,
  );
  fireEvent.click(screen.getByRole("button", { name: "Chat" }));
  fireEvent.click(await screen.findByRole("button", { name: "Sign in" }));

  pending = seatLink;
  await act(async () => opened());

  expect(screen.getByRole("button", { name: "Not now" })).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: "Not now" }));
  await waitFor(() =>
    expect(
      within(spaceMenu()).getByRole("button", {
        name: /^Inbox/,
        current: "page",
      }),
    ).toBeTruthy(),
  );
});

test("a garam address waits on the first bot's screen", async () => {
  let opened = () => {};
  let pending: Link | null = null;
  render(
    <App
      core={{
        ...coreOf(async () => []),
        onLinkOpened: (open) => {
          opened = open;
          return () => {};
        },
        takeLink: async () => {
          const taken = pending;
          pending = null;
          return taken;
        },
      }}
    />,
  );
  await screen.findByText("Name your first bot");
  const inbox = () =>
    within(spaceMenu()).queryByRole("button", {
      name: /^Inbox/,
      current: "page",
    });

  pending = seatLink;
  await act(async () => opened());
  expect(inbox()).toBeNull();

  toMenu("Chat");
  await waitFor(() => expect(inbox()).toBeTruthy());
});

test("a garam address waits while a new bot is being made", async () => {
  let opened = () => {};
  let pending: Link | null = null;
  render(
    <App
      core={{
        ...coreOf(async () => [bot("ada")]),
        onLinkOpened: (open) => {
          opened = open;
          return () => {};
        },
        takeLink: async () => {
          const taken = pending;
          pending = null;
          return taken;
        },
      }}
    />,
  );
  toBots();
  fireEvent.click(
    await within(screen.getByRole("main")).findByRole("button", {
      name: "New bot",
    }),
  );
  const inbox = () =>
    within(spaceMenu()).queryByRole("button", {
      name: /^Inbox/,
      current: "page",
    });

  pending = seatLink;
  await act(async () => opened());
  expect(inbox()).toBeNull();

  toMenu("Chat");
  await waitFor(() => expect(inbox()).toBeTruthy());
});

test("starts a chat from the chats' row on another screen", async () => {
  await show([]);

  fireEvent.click(screen.getByRole("button", { name: "New chat" }));

  expect(await screen.findByRole("dialog", { name: "New chat" })).toBeDefined();
});

test("goes back and forward between the screens of the menu", async () => {
  await show([bot("reviewer"), bot("helper")]);
  const heading = () => screen.getByRole("heading", { level: 1 }).textContent;
  const bots = heading();
  fireEvent.pointerDown(pick(/^reviewer/));
  fireEvent.click(pick(/^reviewer/));
  await waitFor(() => expect(heading()).toBe("reviewer"));

  fireEvent.keyDown(document.body, { key: "ArrowLeft", altKey: true });
  await waitFor(() => expect(heading()).toBe(bots));

  fireEvent.keyDown(document.body, { key: "ArrowRight", altKey: true });
  await waitFor(() => expect(heading()).toBe("reviewer"));
});

test("keeps the screens shown before the account was read", async () => {
  vi.useFakeTimers({ toFake: ["Date"], now: NOW });
  let answer = () => {};
  const late = new Promise<void>((done) => (answer = done));
  const base = coreOf(async () => [bot("reviewer"), bot("helper")]);
  render(<App core={{ ...base, me: async () => (await late, base.me()) }} />);
  toBots();
  await screen.findByRole("heading", { level: 1 });
  const heading = () => screen.getByRole("heading", { level: 1 }).textContent;
  const bots = heading();
  fireEvent.pointerDown(pick(/^reviewer/));
  fireEvent.click(pick(/^reviewer/));
  await waitFor(() => expect(heading()).toBe("reviewer"));

  await act(async () => answer());
  fireEvent.keyDown(document.body, { key: "ArrowLeft", altKey: true });
  await waitFor(() => expect(heading()).toBe(bots));
});

// An update starts the daemon anew under a window already reading it.
test("reads the engines again after the daemon's next answer", async () => {
  vi.useFakeTimers();
  const engines = vi
    .fn<Core["engines"]>()
    .mockRejectedValue(new Error("daemon down"));
  render(<App core={{ ...coreOf(async () => [bot("helper")]), engines }} />);
  await act(() => vi.advanceTimersByTimeAsync(0));
  expect(screen.getByRole("alert").textContent).toContain("daemon down");

  engines.mockResolvedValue([]);
  await act(() => vi.advanceTimersByTimeAsync(5_000));

  expect(screen.queryByRole("alert")).toBeNull();
});

test("a sign-in garam ended goes to the sign-in screen, saying so", async () => {
  let ended = false;
  render(
    <App
      core={{
        ...coreOf(async () => []),
        signedIn: async () => !ended,
        signInEnded: async () => ended,
      }}
    />,
  );
  await screen.findByRole("button", { name: "Settings" });
  expect(screen.queryByText("Your sign-in ended. Sign in again.")).toBeNull();

  ended = true;

  expect(
    await screen.findByText(
      "Your sign-in ended. Sign in again.",
      {},
      { timeout: 7_000 },
    ),
  ).toBeTruthy();
  expect(screen.getByRole("button", { name: "Sign in" })).toBeTruthy();
}, 10_000);

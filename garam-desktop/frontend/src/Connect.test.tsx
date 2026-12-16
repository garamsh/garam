import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { Origin } from "../bindings/github.com/garamsh/garam/bot/api/daemon/v1alpha1";
import {
  type Orgs,
  OrgsState,
  type Registration,
  RegistrationState,
} from "./account";
import { App } from "./App";
import {
  AdmitOutcome,
  DeveloperOutcome,
  EngineLoginOutcome,
  type Bot,
  type Core,
  Fault,
  ListingState,
  MemoryState,
  StartOutcome,
} from "./place";
import { stubAccount } from "./stubAccount";
import { stubLogin } from "./stubLogin";
import { stubSettings } from "./stubSettings";
import { stubHub } from "./stubHub";
import { stubWorkspace } from "./workspaceKind";
import { stubCluster } from "./stubCluster";
import { stubOrganization } from "./stubOrganization";
import { stubCowork } from "./stubCowork";
import { stubRegisteredBots } from "./stubRegisteredBots";
import { PROGRESS_MS } from "./useConnection";

afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

const ORGS: Orgs = {
  state: OrgsState.OrgsAllowed,
  orgs: [
    { id: "o1", name: "Acme" },
    { id: "o2", name: "Globex" },
  ],
};

const CODE = {
  url: "https://garam.example/device?code=WDJB-MJHT",
  userCode: "WDJB-MJHT",
  expiresIn: 600,
};

const BOT: Bot = {
  name: "helper",
  owner: "",
  origin: Origin.OriginFile,
  revision: "",
  role: "",
  stopped: false,
  stopping: false,
  activity: { finished: [] },
  fault: Fault.NoFault,
};

const held = (state: Registration["state"], message = ""): Registration => ({
  id: "r1",
  state,
  message,
});

const coreOf = (over: Partial<Core> = {}, bots: Bot[] = []): Core => ({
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
    bots,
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
  copy: async () => {},
  stop: async () => ({ afterCurrentUnsupported: false }),
  start: async () => {},
  restart: async () => {},
  deleteBot: async () => ({ deleted: true, afterCurrentUnsupported: false }),
  memory: async () => ({ state: MemoryState.MemoryRead, lines: [], files: [] }),
  forgetMemory: async () => ({ state: MemoryState.MemoryDone }),
  openLink: () => {},
  orgs: async () => ORGS,
  defaultName: async () => "sauce-desktop",
  ...over,
});

const heading = (name: string) => screen.findByRole("heading", { name });
const click = (name: string) =>
  fireEvent.click(screen.getByRole("button", { name }));

// The app opens on making the first bot: connecting is on the Bots
// screen.
const toBots = () => click("Bots");

// Opens the sign-in from the sidebar.
async function openSignIn() {
  toBots();
  fireEvent.click(await screen.findByRole("button", { name: "Sign in" }));
  await heading("Sign in to garam");
}

test("signs in by the device grant from the signed-out screen", async () => {
  let approve = () => {};
  const openLink = vi.fn();
  render(
    <App
      core={coreOf({
        signedIn: async () => false,
        startSignIn: async () => CODE,
        finishSignIn: () => new Promise<void>((done) => (approve = done)),
        openLink,
      })}
    />,
  );
  await openSignIn();

  click("Sign in");

  expect(await screen.findByText("WDJB-MJHT")).toBeDefined();
  expect(openLink).toHaveBeenCalledWith(CODE.url);

  await act(async () => approve());

  await heading("No bots on this PC yet");
  expect(screen.getByRole("button", { name: "Connect this PC" })).toBeDefined();
  expect(screen.getByRole("button", { name: "Account" })).toBeDefined();
});

test("says why a sign-in failed and offers it again", async () => {
  render(
    <App
      core={coreOf({
        signedIn: async () => false,
        startSignIn: async () => CODE,
        finishSignIn: async () => {
          throw new Error("the sign-in was denied");
        },
      })}
    />,
  );
  await openSignIn();

  click("Sign in");

  expect((await screen.findByRole("alert")).textContent).toBe(
    "Couldn’t sign in: the sign-in was denied",
  );
  expect(screen.getByRole("button", { name: "Sign in" })).toBeDefined();
});

test("ends the core's wait when the sign-in is cancelled", async () => {
  let signal: AbortSignal | undefined;
  render(
    <App
      core={coreOf({
        signedIn: async () => false,
        startSignIn: async () => CODE,
        finishSignIn: (given) => {
          signal = given;
          return new Promise<void>(() => {});
        },
      })}
    />,
  );
  await openSignIn();
  click("Sign in");
  await screen.findByText("WDJB-MJHT");

  click("Cancel");

  expect(signal?.aborted).toBe(true);
  await heading("Sign in to garam");
});

test("keeps the bots of a signed-out PC and offers signing in", async () => {
  render(<App core={coreOf({ signedIn: async () => false }, [BOT])} />);
  toBots();
  await heading("helper");

  click("Sign in");

  await heading("Sign in to garam");
  click("Not now");
  await heading("helper");
});

test("signs out from the account menu", async () => {
  const signOut = vi.fn(async () => {});
  render(<App core={coreOf({ signOut })} />);
  toBots();
  await heading("No bots on this PC yet");

  fireEvent.keyDown(await screen.findByRole("button", { name: "Account" }), {
    key: "Enter",
  });
  fireEvent.click(await screen.findByRole("menuitem", { name: "Sign out" }));

  expect(await screen.findByRole("button", { name: "Sign in" })).toBeDefined();
  expect(signOut).toHaveBeenCalled();
});

async function openDialog(over: Partial<Core> = {}) {
  render(<App core={coreOf(over)} />);
  toBots();
  fireEvent.click(
    await screen.findByRole("button", { name: "Connect this PC" }),
  );
}

async function submit() {
  await screen.findByRole("option", { name: "Acme" });
  await screen.findByDisplayValue("sauce-desktop");
  click("Connect");
}

test("connects with the first organization and the host name", async () => {
  const connect = vi.fn<Core["connect"]>(() => new Promise(() => {}));
  await openDialog({ connect });

  await submit();

  expect(connect).toHaveBeenCalledWith("o1", "sauce-desktop");
  screen.getByRole("heading", { name: "Connecting this PC" });
  expect(screen.getByRole("status").textContent).toBe(
    "Creating sauce-desktop in garam…",
  );
});

test("connects with the organization and name the person chose", async () => {
  const connect = vi.fn<Core["connect"]>(() => new Promise(() => {}));
  await openDialog({ connect });
  await screen.findByDisplayValue("sauce-desktop");
  await screen.findByRole("option", { name: "Globex" });

  fireEvent.change(screen.getByLabelText("Organization"), {
    target: { value: "o2" },
  });
  fireEvent.change(screen.getByLabelText("Name of this PC"), {
    target: { value: "study" },
  });
  click("Connect");

  expect(connect).toHaveBeenCalledWith("o2", "study");
});

test("names a lone organization without a choice, and offers Cancel", async () => {
  await openDialog({
    orgs: async () => ({
      state: OrgsState.OrgsAllowed,
      orgs: [{ id: "o1", name: "Acme" }],
    }),
  });

  await screen.findByText("Acme");
  expect(screen.queryByRole("combobox")).toBeNull();
  expect(screen.getByRole("button", { name: "Cancel" })).toBeDefined();
});

test("says a person with no organization is in none", async () => {
  await openDialog({
    orgs: async () => ({ state: OrgsState.OrgsNone, orgs: null }),
  });

  await screen.findByText(
    "A PC is connected to an organization, and you aren’t in one yet. Create one in garam, or ask someone to invite you, then try again.",
  );
});

test.each([
  [OrgsState.OrgsNone, "You’re not in an organization yet"],
  [OrgsState.OrgsNotAllowed, "You can’t connect a PC"],
] as const)(
  "explains the refusal %s and offers no connect",
  async (state, title) => {
    await openDialog({ orgs: async () => ({ state, orgs: null }) });

    await heading(title);
    expect(screen.queryByRole("button", { name: "Connect" })).toBeNull();
    expect(screen.getByRole("button", { name: "Try again" })).toBeDefined();
  },
);

test("reads the organizations again after a failed read", async () => {
  const orgs = vi
    .fn<Core["orgs"]>()
    .mockRejectedValueOnce(new Error("the API answered 500"))
    .mockResolvedValue(ORGS);
  await openDialog({ orgs });
  expect((await screen.findByRole("alert")).textContent).toBe(
    "Couldn’t read your organizations: the API answered 500",
  );

  click("Try again");

  await screen.findByRole("option", { name: "Acme" });
});

test("keeps the form and says why where connecting fails", async () => {
  await openDialog({
    connect: async () => {
      throw new Error("the daemon does not answer");
    },
  });

  await submit();

  expect((await screen.findByRole("alert")).textContent).toBe(
    "Couldn’t connect this PC. Try again.",
  );
  expect(screen.queryByText("the daemon does not answer")).toBeNull();
  click("Details");
  screen.getByText("the daemon does not answer");
  expect(screen.getByRole("button", { name: "Connect" })).toBeDefined();
});

const connected = (first: Registration) => async () => ({
  place: {
    grn: "",
    name: "sauce-desktop",
    org: "",
    installation: "",
    instance: "",
  },
  registration: first,
});

// Runs one wait of the progress poll.
const tick = () => act(() => vi.advanceTimersByTimeAsync(PROGRESS_MS));

const waiting = () => {
  screen.getByRole("heading", { name: "Connecting this PC" });
  expect(screen.getByRole("status").textContent).toBe(
    "Setting up sauce-desktop on this PC…",
  );
};

test("follows the progress from pending to registered", async () => {
  const progress = vi
    .fn<Core["progress"]>()
    .mockResolvedValueOnce(held(RegistrationState.RegistrationClaimed))
    .mockResolvedValue(held(RegistrationState.RegistrationRegistered));
  const openLink = vi.fn();
  await openDialog({
    connect: connected(held(RegistrationState.RegistrationPending)),
    progress,
    openLink,
  });
  await screen.findByRole("option", { name: "Acme" });
  vi.useFakeTimers();

  await act(async () => click("Connect"));
  waiting();
  await tick();
  waiting();
  await tick();
  screen.getByRole("heading", { name: "This PC is connected" });
  await tick();

  expect(progress).toHaveBeenCalledTimes(2);
  await act(async () => click("Open garam"));
  expect(openLink).toHaveBeenCalledWith("https://garam.example");
  click("Close");
  expect(
    screen.getByText("This PC is connected. Put a bot on it from garam."),
  ).toBeDefined();
  expect(screen.queryByRole("button", { name: "Connect this PC" })).toBeNull();
});

test("keeps the progress across closing the dialog", async () => {
  await openDialog({
    connect: connected(held(RegistrationState.RegistrationPending)),
  });
  await submit();
  await heading("Connecting this PC");

  click("Close");
  click("Connect this PC");

  await heading("Connecting this PC");
});

test.each([
  [
    RegistrationState.RegistrationFailed,
    "Couldn’t connect this PC",
    "the token was refused",
  ],
  [RegistrationState.RegistrationExpired, "The request ran out of time", ""],
] as const)(
  "says what to do where it is %s, and starts over",
  async (state, title, said) => {
    await openDialog({ connect: connected(held(state, said)) });
    await submit();
    await heading(title);
    if (said) {
      click("Details");
      screen.getByText(said);
    }

    click("Try again");

    await screen.findByRole("button", { name: "Connect" });
  },
);

test("shows a state this app does not know as still connecting", async () => {
  await openDialog({
    connect: connected(held(RegistrationState.RegistrationUnknown)),
  });

  await submit();

  await heading("Still connecting");
});

test("keeps asking after a failed progress read and says so", async () => {
  const progress = vi
    .fn<Core["progress"]>()
    .mockRejectedValueOnce(new Error("the daemon holds no such registration"))
    .mockResolvedValue(held(RegistrationState.RegistrationClaimed));
  await openDialog({
    connect: connected(held(RegistrationState.RegistrationPending)),
    progress,
  });
  await screen.findByRole("option", { name: "Acme" });
  vi.useFakeTimers();
  await act(async () => click("Connect"));

  await tick();
  expect(screen.getByRole("alert").textContent).toBe(
    "Couldn’t check just now: the daemon holds no such registration",
  );
  screen.getByRole("button", { name: "Try again" });
  await tick();

  waiting();
  expect(screen.queryByRole("alert")).toBeNull();
});

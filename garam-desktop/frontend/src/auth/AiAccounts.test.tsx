import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  within,
} from "@testing-library/react";
import { afterEach, beforeEach, expect, test, vi } from "vitest";

import { AiAccounts } from "./AiAccounts";
import {
  type AccountsAnswer,
  AccountsState,
  type Core,
  type EngineAccount,
  type LoginAnswer,
  LoginState,
} from "../core/place";
import { ENGINES, type ShownAccount } from "./accounts";
import { LanguageProvider } from "../i18n";
import { HelpOpener } from "../lib/help";
import { AccountsProvider, SignInNeeded } from "./SignIns";
import { stubCore } from "../testing/stubCore";
import { catalog } from "../testing/stubSettings";
import { Transcript } from "../chat/Transcript";

beforeEach(() => {
  localStorage.clear();
  vi.spyOn(console, "error").mockImplementation(() => {});
});
afterEach(() => {
  cleanup();
  vi.useRealTimers();
  vi.restoreAllMocks();
});

const account = (over: Partial<ShownAccount> = {}): ShownAccount => ({
  id: "default",
  label: "sam@example.com",
  kind: "subscription",
  state: "ready",
  ...over,
});
const second = account({ id: "b", label: "team@example.com" });
const read = (accounts: EngineAccount[]): AccountsAnswer => ({
  state: AccountsState.AccountsRead,
  accounts,
  detail: "",
});
const none: AccountsAnswer = {
  state: AccountsState.AccountsNone,
  accounts: [],
  detail: "",
};

// A core whose Claude Code has these accounts and no other engine any.
function core(accounts: ShownAccount[], over: Partial<Core> = {}): Core {
  return stubCore({
    listAccounts: async (harness: string) =>
      harness === "claude-code" ? read(accounts) : none,
    ...over,
  });
}

const session = (
  state: string,
  over: Record<string, unknown> = {},
): LoginAnswer => ({
  state: LoginState.LoginRead,
  detail: "",
  login: {
    harness: "claude-code",
    state: "missing",
    session: { id: "s1", state, ...over },
  } as never,
});
const pasting = session("waitingForCode", {
  url: "https://auth.example/a",
  takesCode: true,
});

// A place's switches, both engines' alike.
const switches = (on: boolean | null, setAuto = vi.fn(async () => {})) => ({
  auto: async () => ({ claude: on, codex: on === true }),
  setAuto,
  settle: vi.fn(async () => {}),
});
// A core whose Codex has two accounts and no other engine any.
const codexCore = (over: Partial<Core>) =>
  core([], {
    listAccounts: async (harness: string) =>
      harness === "codex" ? read([account(), second]) : none,
    ...over,
  });

async function show(one: Core, chat?: string) {
  render(
    <AccountsProvider core={one}>
      {chat ? <SignInNeeded bot={chat} /> : <AiAccounts core={one} />}
    </AccountsProvider>,
  );
  await act(async () => {});
}
const click = async (name: string) => {
  fireEvent.click(screen.getByRole("button", { name }));
  await act(async () => {});
};
const openMenu = async (label: string) => {
  fireEvent.keyDown(screen.getByRole("button", { name: `More for ${label}` }), {
    key: "Enter",
  });
  await act(async () => {});
};

test("draws nothing a daemon did not answer: no switch, no usage, no in use", async () => {
  await show(core([account(), second]));

  expect(screen.getByRole("heading", { name: "Claude" })).toBeDefined();
  expect(screen.getByText("team@example.com")).toBeDefined();
  expect(screen.queryByRole("switch")).toBeNull();
  expect(screen.queryByRole("meter")).toBeNull();
  expect(screen.queryByText("In use")).toBeNull();
  expect(screen.queryByRole("button", { name: "Switch" })).toBeNull();
  expect(screen.queryByRole("button", { name: /^Move / })).toBeNull();
});

test("names a login whose owner is not known yet in the app's language, and no other by it", async () => {
  localStorage.setItem("garam-desktop:language", "ko");
  render(
    <LanguageProvider
      core={{ language: async () => "ko", setLanguage: async (l) => l }}
    >
      <AccountsProvider
        core={core([account({ label: "This PC's login" }), second])}
      >
        <AiAccounts
          core={core([account({ label: "This PC's login" }), second])}
        />
      </AccountsProvider>
    </LanguageProvider>,
  );

  expect(await screen.findByText("이 PC의 로그인")).toBeDefined();
  expect(screen.queryByText("This PC's login")).toBeNull();
  expect(screen.getByText("team@example.com")).toBeDefined();
});

test("shows the usage, the limit's end and the account in use", async () => {
  const later = new Date(Date.now() + 3_600_000).toISOString();
  const asOf = new Date().toISOString();
  const use = vi.fn(async () => read([account()]));
  await show(
    core(
      [
        account({
          inUse: true,
          usage: [{ window: "fiveHour", percent: 57, asOf }],
        }),
        {
          ...second,
          usage: [
            { window: "fiveHour", limited: true, resetsAt: later, asOf },
            { window: "week", asOf },
            // Past its reset, so it says nothing of now.
            {
              window: "week",
              percent: 99,
              resetsAt: new Date(0).toISOString(),
              asOf,
            },
          ],
        },
      ],
      { accountSwitching: { use, ...switches(false) } },
    ),
  );

  expect(screen.getByText("In use")).toBeDefined();
  expect(screen.getByText("57%")).toBeDefined();
  expect(screen.getByText(/^Back at /)).toBeDefined();
  expect(screen.queryByText("99%")).toBeNull();
  // A share the engine did not name has no bar.
  expect(screen.getAllByRole("meter")).toHaveLength(2);

  await click("Switch");
  expect(use).toHaveBeenCalledWith("claude-code", "b");
});

test("asks once before Codex moves on by itself, then offers the order", async () => {
  const setAuto = vi.fn(async () => {});
  const orderAccounts = vi.fn(async () => read([second, account()]));
  await show(
    codexCore({
      orderAccounts,
      accountSwitching: switches(false, setAuto),
    }),
  );

  fireEvent.click(screen.getByRole("switch"));
  await act(async () => {});
  expect(setAuto).not.toHaveBeenCalled();
  expect(screen.queryByRole("button", { name: /^Move / })).toBeNull();
  await click("Turn on");
  expect(setAuto).toHaveBeenCalledWith("codex", true);
  // The rows follow the switch at once, both ways.
  expect(
    screen.getByRole("button", { name: "Move sam@example.com" }),
  ).toBeDefined();
  fireEvent.click(screen.getByRole("switch"));
  await act(async () => {});
  expect(screen.queryByRole("button", { name: /^Move / })).toBeNull();

  cleanup();
  await show(
    codexCore({
      orderAccounts,
      accountSwitching: switches(true, setAuto),
    }),
  );
  fireEvent.keyDown(
    screen.getByRole("button", { name: "Move sam@example.com" }),
    { key: "ArrowDown" },
  );
  await act(async () => {});
  expect(orderAccounts).toHaveBeenCalledWith("codex", ["b", "default"]);
});

test("turns Claude's switch off and on again without asking", async () => {
  const setAuto = vi.fn(async () => {});
  await show(
    core([account(), second], {
      accountSwitching: switches(true, setAuto),
    }),
  );

  fireEvent.click(screen.getByRole("switch"));
  await act(async () => {});
  expect(setAuto).toHaveBeenLastCalledWith("claude-code", false);
  fireEvent.click(screen.getByRole("switch"));
  await act(async () => {});
  expect(setAuto).toHaveBeenLastCalledWith("claude-code", true);
  expect(screen.queryByRole("alertdialog")).toBeNull();
});

test("has no switch for one account", async () => {
  await show(core([account()], { accountSwitching: switches(true) }));

  expect(screen.queryByRole("switch")).toBeNull();
});

// What the app settles Claude's switch to where nothing has set it, by
// what an older app left on this PC.
test.each([
  ["never turned on", undefined, true],
  ["turned on, then off", "garam-desktop:account-auto-switch-asked", false],
  ["turned off here", "garam-desktop:account-auto-switch-claude-off", false],
])("settles a PC that %s", async (_, key, on) => {
  if (key) localStorage.setItem(key, "1");
  let claude: boolean | null = null;
  const settle = vi.fn(async (to: boolean) => {
    claude = to;
  });
  await show(
    core([account(), second], {
      accountSwitching: {
        auto: async () => ({ claude, codex: false }),
        setAuto: vi.fn(),
        settle,
      },
    }),
  );

  expect(settle).toHaveBeenCalledWith(on);
  expect(screen.getByRole("switch").getAttribute("aria-checked")).toBe(
    String(on),
  );
  expect(
    screen.getByText("Also applies to bots registered to organization seats."),
  ).toBeTruthy();
});

test("settles a PC whose marks cannot be read to off", async () => {
  vi.spyOn(Storage.prototype, "getItem").mockImplementation(() => {
    throw new Error("storage is blocked");
  });
  const settle = vi.fn(async () => {});
  await show(
    core([account(), second], {
      accountSwitching: { ...switches(null), settle },
    }),
  );

  expect(settle).toHaveBeenCalledWith(false);
});

test("shows no switch the app could not settle", async () => {
  vi.spyOn(console, "error").mockImplementation(() => {});
  await show(
    core([account(), second], {
      accountSwitching: {
        ...switches(null),
        settle: vi.fn(async () => {
          throw new Error("the daemon is gone");
        }),
      },
    }),
  );

  expect(screen.queryByRole("switch")).toBeNull();
});

test("a switch the place did not take stays as it was and says so", async () => {
  vi.spyOn(console, "error").mockImplementation(() => {});
  const setAuto = vi
    .fn(async () => {})
    .mockRejectedValueOnce(new Error("the daemon is gone"));
  await show(
    core([account(), second], {
      accountSwitching: switches(true, setAuto),
    }),
  );

  const toggle = screen.getByRole("switch");
  fireEvent.click(toggle);
  await act(async () => {});
  expect(toggle.getAttribute("aria-checked")).toBe("true");
  expect(screen.getByRole("alert").textContent).toBe(
    "Could not change it. Try again.",
  );

  fireEvent.click(toggle);
  await act(async () => {});
  expect(toggle.getAttribute("aria-checked")).toBe("false");
  expect(screen.queryByRole("alert")).toBeNull();
});

test("an engine with no login shows only the button, which opens the browser", async () => {
  const openLink = vi.fn();
  const startAccountLogin = vi.fn(async () => pasting);
  await show(
    core([account({ state: "missing" })], { openLink, startAccountLogin }),
  );

  expect(screen.queryByText("sam@example.com")).toBeNull();
  expect(screen.queryByRole("button", { name: "Add an account" })).toBeNull();

  await click("Sign in");
  expect(startAccountLogin).toHaveBeenCalledWith("claude-code", "default");
  expect(openLink).toHaveBeenCalledWith("https://auth.example/a");
  expect(screen.getByLabelText("Paste the code")).toBeDefined();
});

test("a pasted code goes at once, and a wrong one asks for another", async () => {
  vi.useFakeTimers({ shouldAdvanceTime: true });
  const openLink = vi.fn();
  const startAccountLogin = vi.fn(async () => pasting);
  const answerAccountLogin = vi.fn(async () => session("failed"));
  await show(
    core([account()], { openLink, startAccountLogin, answerAccountLogin }),
  );

  await click("Add an account");
  expect(screen.getByText(/Bots can read this login/)).toBeDefined();
  fireEvent.paste(screen.getByLabelText("Paste the code"), {
    clipboardData: { getData: () => " abc " },
  });
  await act(async () => {});

  expect(answerAccountLogin).toHaveBeenCalledWith("claude-code", "s1", "abc");
  expect(screen.getByRole("alert").textContent).toBe("That code did not work");
  expect(startAccountLogin).toHaveBeenCalledTimes(2);
  // The new address waits for the person to ask.
  expect(openLink).toHaveBeenCalledTimes(1);
  await click("Open the browser again");
  expect(openLink).toHaveBeenCalledTimes(2);
});

test("a sign-in to Claude under way becomes one to a Console account, and stays one after a wrong code", async () => {
  const openLink = vi.fn();
  let runs = false;
  const startAccountLogin = vi.fn(
    async (_harness: string, _account: string, method?: string) => {
      if (runs) return { state: LoginState.LoginBusy, detail: "" };
      runs = true;
      return session("waitingForCode", {
        id: method ? "s2" : "s1",
        url: `https://auth.example/${method ?? "claude"}`,
        takesCode: true,
      });
    },
  );
  const cancelAccountLogin = vi.fn(async () => {
    runs = false;
    return session("cancelled");
  });
  const answerAccountLogin = vi.fn(async () => {
    runs = false;
    return session("failed", { id: "s2" });
  });
  await show(
    core([account({ state: "missing" })], {
      openLink,
      startAccountLogin,
      cancelAccountLogin,
      answerAccountLogin,
    }),
  );
  await click("Sign in");
  expect(screen.getByText("You pay for what you use")).toBeDefined();
  startAccountLogin.mockClear();
  await click("Sign in with a Claude Console account");

  expect(cancelAccountLogin).toHaveBeenCalledTimes(1);
  expect(startAccountLogin).toHaveBeenLastCalledWith(
    "claude-code",
    "default",
    "console",
  );
  expect(openLink).toHaveBeenLastCalledWith("https://auth.example/console");
  const toConsole = { name: "Sign in with a Claude Console account" };
  expect(screen.queryByRole("button", toConsole)).toBeNull();

  fireEvent.paste(screen.getByLabelText("Paste the code"), {
    clipboardData: { getData: () => "abc" },
  });
  await act(async () => {});
  expect(answerAccountLogin).toHaveBeenCalledWith("claude-code", "s2", "abc");
  expect(startAccountLogin).toHaveBeenCalledTimes(3);
  expect(startAccountLogin).toHaveBeenLastCalledWith(
    "claude-code",
    "default",
    "console",
  );
});

test("a Console account says so and is signed in again the same way, or by the usual one", async () => {
  const startAccountLogin = vi.fn(async () => pasting);
  await show(
    core([account({ state: "expired", method: "console" })], {
      startAccountLogin,
      cancelAccountLogin: async () => session("cancelled"),
    }),
  );
  expect(screen.getByText("Console")).toBeDefined();

  await click("Sign in");
  expect(startAccountLogin).toHaveBeenLastCalledWith(
    "claude-code",
    "default",
    "console",
  );
  await click("Sign in with a Claude subscription");
  expect(startAccountLogin).toHaveBeenLastCalledWith("claude-code", "default");
});

test("a daemon too old for a Console account keeps the sign-in that runs", async () => {
  const cancelAccountLogin = vi.fn(async () => session("cancelled"));
  await show(
    core([account({ state: "missing" })], {
      startAccountLogin: async (_harness, _account, method) =>
        method ? { state: LoginState.LoginDaemonOlder, detail: "" } : pasting,
      cancelAccountLogin,
    }),
  );
  await click("Sign in");
  await click("Sign in with a Claude Console account");

  expect(screen.getByRole("alert").textContent).toBe(
    "Update garam-bot on this PC to sign in with a Console account.",
  );
  expect(cancelAccountLogin).not.toHaveBeenCalled();
  expect(screen.getByLabelText("Paste the code")).toBeDefined();
});

test("a device sign-in shows its code and ends by itself", async () => {
  vi.useFakeTimers({ shouldAdvanceTime: true });
  const accountLogin = vi.fn(async () => session("succeeded"));
  await show(
    core([account({ state: "expired" })], {
      startAccountLogin: async () =>
        session("waitingForCode", { url: "u", userCode: "ABCD" }),
      accountLogin,
    }),
  );

  await click("Sign in");
  expect(screen.getByText("ABCD")).toBeDefined();
  await act(() => vi.advanceTimersByTimeAsync(2_100));

  expect(accountLogin).toHaveBeenCalledWith("claude-code");
  expect(screen.queryByText("ABCD")).toBeNull();
});

test("says when the wait for a code ended, and reads nothing before", async () => {
  vi.useFakeTimers({ shouldAdvanceTime: true });
  const accountLogin = vi.fn(async () => session("expired"));
  await show(
    core([account({ state: "expired" })], {
      startAccountLogin: async () =>
        session("waitingForCode", {
          url: "u",
          takesCode: true,
          expiresAt: new Date(Date.now() + 5_000).toISOString(),
        }),
      accountLogin,
    }),
  );

  await click("Sign in");
  await act(() => vi.advanceTimersByTimeAsync(3_000));
  expect(accountLogin).not.toHaveBeenCalled();
  await act(() => vi.advanceTimersByTimeAsync(5_000));

  expect(screen.getByRole("alert").textContent).toContain("in time");
  expect(screen.queryByRole("textbox")).toBeNull();
  expect(screen.getByRole("button", { name: "Cancel" })).toBeDefined();
});

test("does not say again that a sign-in expired once the page was left", async () => {
  vi.useFakeTimers({ shouldAdvanceTime: true });
  const one = core([account({ state: "expired" })], {
    startAccountLogin: async () =>
      session("waitingForCode", {
        url: "u",
        takesCode: true,
        expiresAt: new Date(Date.now() + 1_000).toISOString(),
      }),
    accountLogin: async () => session("expired"),
  });
  const page = (key: string) => (
    <AccountsProvider core={one}>
      <AiAccounts key={key} core={one} />
    </AccountsProvider>
  );
  const { rerender } = render(page("first"));
  await act(async () => {});
  await click("Sign in");
  await act(() => vi.advanceTimersByTimeAsync(5_000));
  expect(screen.getByRole("alert").textContent).toContain("in time");

  rerender(page("again"));
  await act(async () => {});

  expect(screen.queryByRole("alert")).toBeNull();
});

test("disconnects after a confirmation, and never the engine's own login", async () => {
  const removeAccount = vi.fn(async () => read([account()]));
  await show(core([account(), second], { removeAccount }));

  await openMenu("sam@example.com");
  expect(screen.queryByRole("menuitem", { name: "Disconnect" })).toBeNull();
  fireEvent.keyDown(screen.getByRole("menu"), { key: "Escape" });
  await act(async () => {});

  await openMenu("team@example.com");
  fireEvent.click(screen.getByRole("menuitem", { name: "Disconnect" }));
  await act(async () => {});
  expect(removeAccount).not.toHaveBeenCalled();
  await click("Disconnect");

  expect(removeAccount).toHaveBeenCalledWith("claude-code", "b");
});

test("says a failed read in one line, and keeps the daemon's words for the log", async () => {
  const failure = new Error("GET /daemon/v1alpha1/logins: 500");
  await show(
    core([], {
      listAccounts: async () => {
        throw failure;
      },
    }),
  );

  expect(screen.getByRole("alert").textContent).toContain(
    "Could not load the accounts",
  );
  expect(screen.queryByText(/GET \/daemon/)).toBeNull();
  expect(console.error).toHaveBeenCalledWith(failure);
});

test("says the owner alone signs in where the daemon refuses this person", async () => {
  await show(
    core([], {
      login: async () => ({ state: LoginState.LoginForbidden, detail: "" }),
    }),
  );

  expect(screen.getByText(/Only this PC's owner/)).toBeDefined();
});

test("opens the folders of the records that were not moved", async () => {
  const openLeftRecords = vi.fn(async () => {});
  await show(
    core([account()], {
      leftRecords: async (harness: string) =>
        harness === "claude-code"
          ? [{ folder: "/home/sam/.claude", unknown: 2 }]
          : [],
      openLeftRecords,
    }),
  );

  await click("Open the records that could not be moved");

  expect(openLeftRecords).toHaveBeenCalledWith("claude-code");
  expect(openLeftRecords).toHaveBeenCalledTimes(1);
  // The screen writes no folder's path.
  expect(screen.queryByText(/\/home\/sam/)).toBeNull();
});

test("offers no records where none stayed behind", async () => {
  await show(core([account()]));

  expect(
    screen.queryByRole("button", {
      name: "Open the records that could not be moved",
    }),
  ).toBeNull();
});

test("a chat asks for the sign-in its bot waits for, and no other", async () => {
  const waiting = account({
    state: "expired",
    signIn: "needed",
    waitingBots: ["jin"],
  });
  const openLink = vi.fn();
  await show(
    core([waiting], { openLink, startAccountLogin: async () => pasting }),
    "jin",
  );

  expect(screen.getByText("Claude needs a sign-in")).toBeDefined();
  await click("Sign in");
  expect(openLink).toHaveBeenCalledWith("https://auth.example/a");
  const card = screen.getByRole("region", { name: "Claude needs a sign-in" });
  expect(within(card).getByLabelText("Paste the code")).toBeDefined();

  cleanup();
  await show(core([{ ...waiting, signIn: "mayBeNeeded" }]), "jin");
  expect(screen.queryByText("Claude needs a sign-in")).toBeNull();
});

const busy: LoginAnswer = { state: LoginState.LoginBusy, detail: "" };

test("cancelling a running sign-in tells the daemon and closes the step, by button or Escape", async () => {
  const cancelAccountLogin = vi.fn(async () => session("cancelled"));
  await show(
    core([account()], {
      startAccountLogin: async () => pasting,
      cancelAccountLogin,
    }),
  );

  await click("Add an account");
  await click("Cancel");
  expect(cancelAccountLogin).toHaveBeenCalledTimes(1);
  expect(screen.queryByLabelText("Paste the code")).toBeNull();

  await click("Add an account");
  fireEvent.keyDown(screen.getByLabelText("Paste the code"), { key: "Escape" });
  await act(async () => {});
  expect(cancelAccountLogin).toHaveBeenCalledTimes(2);
  expect(screen.queryByLabelText("Paste the code")).toBeNull();
});

test("a sign-in cancelled before it started is cancelled once it has", async () => {
  let started: (answer: LoginAnswer) => void = () => {};
  const openLink = vi.fn();
  const cancelAccountLogin = vi.fn(async () => session("cancelled"));
  await show(
    core([account()], {
      openLink,
      cancelAccountLogin,
      startAccountLogin: () =>
        new Promise<LoginAnswer>((resolve) => (started = resolve)),
    }),
  );

  await click("Add an account");
  await click("Cancel");
  await act(async () => started(pasting));

  expect(cancelAccountLogin).toHaveBeenCalledTimes(1);
  expect(openLink).not.toHaveBeenCalled();
  expect(screen.queryByLabelText("Paste the code")).toBeNull();
});

test("a sign-in this page does not hold is ended for the one asked for", async () => {
  const startAccountLogin = vi
    .fn(async () => pasting)
    .mockResolvedValueOnce(busy);
  const cancelAccountLogin = vi.fn(async () => session("cancelled"));
  await show(core([account()], { startAccountLogin, cancelAccountLogin }));

  await click("Add an account");

  expect(cancelAccountLogin).toHaveBeenCalledTimes(1);
  expect(startAccountLogin).toHaveBeenCalledTimes(2);
  expect(screen.getByLabelText("Paste the code")).toBeDefined();
});

test("a code that did not get through is said, and kept", async () => {
  await show(
    core([account()], {
      startAccountLogin: async () => pasting,
      answerAccountLogin: async () => {
        throw new Error("reset");
      },
    }),
  );

  await click("Add an account");
  fireEvent.paste(screen.getByLabelText("Paste the code"), {
    clipboardData: { getData: () => "abc" },
  });
  await act(async () => {});

  expect(screen.getByRole("alert").textContent).toBe(
    "The code did not get through. Send it again.",
  );
  const field = screen.getByLabelText("Paste the code") as HTMLInputElement;
  expect(field.value).toBe("abc");
});

test("after a wrong code the browser's button stands out, once the new address is there", async () => {
  let renewed: (answer: LoginAnswer) => void = () => {};
  const startAccountLogin = vi
    .fn(() => new Promise<LoginAnswer>((resolve) => (renewed = resolve)))
    .mockResolvedValueOnce(pasting);
  await show(
    core([account()], {
      startAccountLogin,
      answerAccountLogin: async () => session("failed"),
    }),
  );

  await click("Add an account");
  fireEvent.paste(screen.getByLabelText("Paste the code"), {
    clipboardData: { getData: () => "abc" },
  });
  await act(async () => {});
  const open = () =>
    screen.getByRole("button", {
      name: "Open the browser again",
    }) as HTMLButtonElement;
  expect(open().disabled).toBe(true);
  expect(open().dataset.variant).toBe("default");

  await act(async () => renewed(pasting));
  expect(open().disabled).toBe(false);
});

test("the code field keeps its own menu, and only the handle drags", async () => {
  await show(
    core([account(), second], {
      startAccountLogin: async () => pasting,
      accountSwitching: switches(true),
    }),
  );
  await openMenu("team@example.com");
  fireEvent.click(screen.getByRole("menuitem", { name: "Sign in again" }));
  await act(async () => {});

  const field = screen.getByLabelText("Paste the code");
  // Not prevented, so the field's own menu opens.
  expect(fireEvent.contextMenu(field)).toBe(true);
  expect(screen.queryByRole("menu")).toBeNull();
  expect(field.closest("[draggable=true]")).toBeNull();
  const handle = screen.getByRole("button", { name: "Move team@example.com" });
  expect(handle.getAttribute("draggable")).toBe("true");
});

test("a message keeps its state unless the sign-in line is shown", () => {
  const entries = [
    {
      id: "1",
      sender: "me",
      recipient: "jin",
      body: "hi",
      task: "pending",
      reason: "signInNeeded",
    } as never,
  ];
  const marks = new Map([["1", "queued" as const]]);
  const draw = (signInWaiting: boolean) =>
    render(
      <Transcript
        entries={entries}
        left="jin"
        names={(id) => id}
        marks={marks}
        signInWaiting={signInWaiting}
      />,
    );

  draw(false);
  expect(screen.getByText("No answer yet.")).toBeDefined();
  cleanup();
  draw(true);
  expect(screen.queryByText("No answer yet.")).toBeNull();
});

test("a message that waits for a usage limit says when it goes on, with the day where it is not today", () => {
  const draw = (limitEnds: Date) =>
    render(
      <Transcript
        entries={
          [
            {
              id: "1",
              sender: "me",
              recipient: "jin",
              body: "hi",
              task: "pending",
              reason: "usageLimit",
            },
          ] as never
        }
        left="jin"
        names={(id) => id}
        limitEnds={limitEnds.toISOString()}
      />,
    );
  const at = new Date();
  at.setHours(23, 5, 0, 0);

  draw(at);
  expect(screen.getByText("Usage limit reached. Goes on: 23:05")).toBeDefined();
  cleanup();
  at.setDate(at.getDate() + 2);
  draw(at);
  const day = at.toLocaleDateString("en", { weekday: "long" });
  expect(
    screen.getByText(`Usage limit reached. Goes on: ${day} 23:05`),
  ).toBeDefined();
});

test("the message a bot went on to another account with says so in one line", () => {
  const draw = (movedTo?: string, task = "done") =>
    render(
      <Transcript
        entries={
          [
            {
              id: "1",
              sender: "me",
              recipient: "jin",
              body: "hi",
              task,
              movedTo,
            },
          ] as never
        }
        left="jin"
        names={(id) => id}
      />,
    );

  draw("team@example.com");
  expect(screen.getByText("Switched to team@example.com")).toBeDefined();
  cleanup();
  draw();
  expect(screen.queryByText(/Switched to/)).toBeNull();
});

test("a message whose task ran again from its start says so in one line", () => {
  const draw = (restarted?: boolean) =>
    render(
      <Transcript
        entries={
          [
            {
              id: "1",
              sender: "me",
              recipient: "jin",
              body: "hi",
              task: "done",
              restarted,
            },
            { id: "2", sender: "jin", recipient: "me", body: "the answer" },
          ] as never
        }
        left="jin"
        names={(id) => id}
      />,
    );

  draw(true);
  expect(
    screen
      .getByText("Started again")
      .compareDocumentPosition(screen.getByText("the answer")),
  ).toBe(Node.DOCUMENT_POSITION_FOLLOWING);
  cleanup();
  draw();
  expect(screen.queryByText("Started again")).toBeNull();
});

test("a message says in one line that memory stopped its command or it", () => {
  const draw = (entry: object) =>
    render(
      <Transcript
        entries={
          [
            { id: "1", sender: "me", recipient: "jin", body: "hi", ...entry },
          ] as never
        }
        left="jin"
        names={(id) => id}
      />,
    );

  draw({ task: "done", stoppedForMemory: true });
  expect(screen.getByText("A command was stopped for memory")).not.toBeNull();
  cleanup();
  draw({ task: "failed", reason: "outOfMemory" });
  expect(screen.getByText("Stopped for memory")).not.toBeNull();
  cleanup();
  draw({ task: "done" });
  expect(screen.queryByText(/for memory/)).toBeNull();
});

test("a message its organization's bot did not begin says why in one line", () => {
  for (const [reason, line] of Object.entries({
    organizationRefused:
      "Not started: the organization doesn’t allow this bot to work now",
    organizationStopped: "Not started: the organization stopped this work",
  })) {
    const draw = (task: string) =>
      render(
        <Transcript
          entries={
            [
              {
                id: "1",
                sender: "me",
                recipient: "jin",
                body: "hi",
                task,
                reason,
              },
            ] as never
          }
          left="jin"
          names={(id) => id}
        />,
      );
    draw("failed");
    expect(screen.getByText(line)).toBeDefined();
    cleanup();
    draw("done");
    expect(screen.queryByText(line)).toBeNull();
    cleanup();
  }
});

test("a message its bot forgot the older chat with says so in one line", () => {
  const draw = (forgot?: boolean) =>
    render(
      <Transcript
        entries={
          [
            {
              id: "1",
              sender: "me",
              recipient: "jin",
              body: "hi",
              task: "done",
              forgot,
            },
          ] as never
        }
        left="jin"
        names={(id) => id}
      />,
    );
  const line = "The bot no longer remembers the older part of this chat";

  draw(true);
  expect(screen.getByText(line)).toBeDefined();
  cleanup();
  draw();
  expect(screen.queryByText(line)).toBeNull();
});

test("a message that waits for a model key or its engine says so in one line", () => {
  for (const [reason, line] of Object.entries({
    modelKeysUnlisted: "Waiting: the keys can’t be read yet",
    modelKeyMissing: "Waiting: the saved key can’t be found",
    modelKeyRefused: "Waiting: this bot can’t use its key now",
    noModelKey: "Waiting: this bot has no key yet",
    engineUnanswered: "The AI is not answering. Checking again",
    usageLimit: "Usage limit reached. Waiting for it to end",
    organizationUnreached:
      "Waiting: this bot works for an organization, and garam.sh can’t be reached",
    organizationSignedOut:
      "Waiting: this bot works for an organization. Sign in to garam.sh",
  })) {
    const draw = (task: string) =>
      render(
        <Transcript
          entries={
            [
              {
                id: "1",
                sender: "me",
                recipient: "jin",
                body: "hi",
                task,
                reason,
              },
            ] as never
          }
          left="jin"
          names={(id) => id}
          marks={new Map([["1", "queued" as const]])}
        />,
      );
    draw("pending");
    expect(screen.getByText(line)).toBeDefined();
    expect(screen.queryByText("No answer yet.")).toBeNull();
    cleanup();
    draw("done");
    expect(screen.queryByText(line)).toBeNull();
    cleanup();
  }
});

test("a message to a bot that runs on a model key alone says why it waits and what to do", () => {
  render(
    <Transcript
      entries={
        [
          {
            id: "1",
            sender: "me",
            recipient: "jin",
            body: "an earlier message",
            task: "done",
          },
          {
            id: "2",
            sender: "me",
            recipient: "jin",
            body: "hi",
            task: "pending",
            reason: "noModelKey",
          },
        ] as never
      }
      left="jin"
      names={(id) => id}
      keyAlone
    />,
  );
  expect(screen.getByText("an earlier message")).toBeDefined();
  expect(
    screen.getByText(
      "Waiting: this bot runs on a model key alone. Give it a model key, or choose a free model",
    ),
  ).toBeDefined();
});

test("an engine that could not be read keeps its card, and can be tried again", async () => {
  let broken = true;
  await show(
    core([], {
      listAccounts: async (harness: string) => {
        if (harness === "claude-code") return read([account()]);
        if (harness === "codex" && broken) throw new Error("500");
        return harness === "codex" ? read([second]) : none;
      },
    }),
  );

  const card = screen.getByRole("region", { name: "Codex" });
  expect(within(card).getByRole("alert").textContent).toContain(
    "Could not load the accounts",
  );
  expect(screen.queryByText("Could not change it. Try again.")).toBeNull();

  broken = false;
  await click("Try again");
  expect(screen.getByText("team@example.com")).toBeDefined();
});

test("a change that failed stays said over the next read", async () => {
  vi.useFakeTimers({ shouldAdvanceTime: true });
  const listAccounts = vi.fn(async (harness: string) =>
    harness === "claude-code" ? read([account(), second]) : none,
  );
  await show(
    core([], {
      listAccounts,
      removeAccount: async () => {
        throw new Error("500");
      },
    }),
  );

  await openMenu("team@example.com");
  fireEvent.click(screen.getByRole("menuitem", { name: "Disconnect" }));
  await act(async () => {});
  await click("Disconnect");
  const before = listAccounts.mock.calls.length;
  await act(() => vi.advanceTimersByTimeAsync(10_100));

  expect(listAccounts.mock.calls.length).toBeGreaterThan(before);
  expect(screen.getByRole("alert").textContent).toBe(
    "Could not change it. Try again.",
  );
});

test("an older daemon keeps the PC's Claude login", async () => {
  await show(
    core([], {
      listAccounts: async () => ({
        state: AccountsState.AccountsDaemonOlder,
        accounts: [],
        detail: "",
      }),
      login: async () => ({
        state: LoginState.LoginRead,
        login: { harness: "claude-code", state: "missing" },
        detail: "",
      }),
    }),
  );

  expect(
    screen.getByRole("button", { name: "Sign in to Claude" }),
  ).toBeDefined();
});

test("offers up and down where no switch exists, one order at a time", async () => {
  const orderAccounts = vi.fn(() => new Promise<AccountsAnswer>(() => {}));
  await show(core([account(), second], { orderAccounts }));

  expect(screen.queryByRole("button", { name: /^Move / })).toBeNull();
  await openMenu("sam@example.com");
  fireEvent.click(screen.getByRole("menuitem", { name: "Move down" }));
  await act(async () => {});
  expect(orderAccounts).toHaveBeenCalledWith("claude-code", ["b", "default"]);

  await openMenu("sam@example.com");
  expect(
    screen
      .getByRole("menuitem", { name: "Move down" })
      .getAttribute("aria-disabled"),
  ).toBe("true");
});

test("offers no order while the switch is off", async () => {
  await show(
    core([account({ inUse: true }), second], {
      accountSwitching: switches(false),
    }),
  );

  await openMenu("sam@example.com");
  expect(screen.queryByRole("menuitem", { name: "Move down" })).toBeNull();
});

test("says when a resting account is back beside limits that are not reached", async () => {
  const asOf = new Date().toISOString();
  await show(
    core([
      account({
        state: "resting",
        restUntil: new Date(Date.now() + 3_600_000).toISOString(),
        usage: [{ window: "week", percent: 57, asOf }],
      }),
    ]),
  );

  expect(screen.getByText("57%")).toBeDefined();
  expect(screen.getByText(/^Back at /)).toBeDefined();
});

test("says no time for a limit whose end no engine named", async () => {
  const asOf = new Date().toISOString();
  const restUntil = new Date(Date.now() + 3_600_000).toISOString();
  await show(
    core([
      account({ state: "resting", restUntil, restGuessed: true }),
      account({
        id: "b",
        usage: [{ window: "week", limited: true, asOf }],
      }),
    ]),
  );

  expect(screen.getAllByText("Limit reached")).toHaveLength(2);
  expect(screen.queryByText(/^Back at /)).toBeNull();
  expect(screen.queryByText("100%")).toBeNull();
});

test("says the day a limit ends on another day than this", async () => {
  // The same time of day: a day of a clock change has another length.
  const days = (n: number) => {
    const at = new Date();
    at.setDate(at.getDate() + n);
    return at;
  };
  const later = days(3);
  await show(
    core([
      account({
        usage: [
          {
            window: "week",
            limited: true,
            resetsAt: later.toISOString(),
            asOf: days(-8).toISOString(),
          },
        ],
      }),
      account({
        id: "b",
        usage: [
          {
            window: "week",
            limited: true,
            resetsAt: days(7).toISOString(),
            asOf: days(-6).toISOString(),
          },
        ],
      }),
    ]),
  );

  const day = (at: Date) => at.toLocaleDateString("en", { weekday: "long" });
  const date = (at: Date) =>
    at.toLocaleDateString("en", { month: "short", day: "numeric" });
  const text = (words: string) => new RegExp(`${words},? \\d\\d:\\d\\d$`);
  expect(screen.getByText(text(`^Back at ${day(later)}`))).toBeDefined();
  expect(screen.getByText(text(`^Back at ${date(days(7))}`))).toBeDefined();
  expect(screen.getByTitle(text(`^As of ${date(days(-8))}`))).toBeDefined();
  expect(screen.getByTitle(text(`^As of ${day(days(-6))}`))).toBeDefined();
});

test("draws no limit over a window it does not know", async () => {
  const asOf = new Date().toISOString();
  const usage = [
    { window: "year", percent: 12, asOf },
    { window: "week", percent: 57, asOf },
  ];
  await show(core([{ ...account(), usage } as ShownAccount]));

  expect(screen.getAllByRole("meter")).toHaveLength(1);
  expect(screen.queryByText("12%")).toBeNull();
});

test("draws a free Codex account's thirty days as a month", async () => {
  const usage = [
    { window: "month" as const, percent: 12, asOf: new Date().toISOString() },
  ];
  await show(core([account({ usage })]));

  expect(
    screen.getByRole("meter", { name: "sam@example.com Month" }),
  ).toBeDefined();
});

test("names each meter by its account", async () => {
  const usage = [
    { window: "week" as const, percent: 1, asOf: new Date().toISOString() },
  ];
  await show(core([account({ usage })]));

  expect(
    screen.getByRole("meter", { name: "sam@example.com Week" }),
  ).toBeDefined();
});

test("shows no Claude account or sign-in on a PC without Claude Code", async () => {
  await show(
    core([account({ state: "missing" })], {
      login: async () => ({
        state: LoginState.LoginRead,
        login: { harness: "claude-code", state: "notInstalled" },
        detail: "",
      }),
    }),
  );

  expect(screen.queryByText("sam@example.com")).toBeNull();
  expect(screen.queryByRole("button", { name: "Sign in" })).toBeNull();
  expect(screen.queryByRole("button", { name: "Add an account" })).toBeNull();
  expect(screen.getByRole("button", { name: "Check again" })).toBeDefined();
});

test("Escape gives up only the sign-in the keyboard is in", async () => {
  const cancelAccountLogin = vi.fn(async () => session("cancelled"));
  await show(
    core([account()], {
      startAccountLogin: async () => pasting,
      cancelAccountLogin,
    }),
  );
  await click("Add an account");
  const field = screen.getByLabelText("Paste the code");

  // From elsewhere, as the box of a chat, and while Korean is composed.
  fireEvent.keyDown(document.body, { key: "Escape" });
  fireEvent.keyDown(field, { key: "Escape", isComposing: true });
  await act(async () => {});
  expect(cancelAccountLogin).not.toHaveBeenCalled();

  fireEvent.keyDown(field, { key: "Escape" });
  await act(async () => {});
  expect(cancelAccountLogin).toHaveBeenCalledTimes(1);
});

test("an attempt given up ends and starts nothing when told busy", async () => {
  let answered: (answer: LoginAnswer) => void = () => {};
  const startAccountLogin = vi.fn(
    () => new Promise<LoginAnswer>((resolve) => (answered = resolve)),
  );
  const cancelAccountLogin = vi.fn(async () => session("cancelled"));
  await show(core([account()], { startAccountLogin, cancelAccountLogin }));

  await click("Add an account");
  await click("Cancel");
  await act(async () => answered(busy));

  expect(cancelAccountLogin).not.toHaveBeenCalled();
  expect(startAccountLogin).toHaveBeenCalledTimes(1);
});

test("a late answer of a sign-in given up is not the new one's", async () => {
  vi.useFakeTimers({ shouldAdvanceTime: true });
  const device = session("waitingForCode", { userCode: "AB-12" });
  const next = session("waitingForCode", { id: "s2", userCode: "CD-34" });
  let late: (answer: LoginAnswer) => void = () => {};
  const startAccountLogin = vi
    .fn(async () => next)
    .mockResolvedValueOnce(device);
  await show(
    core([account()], {
      startAccountLogin,
      cancelAccountLogin: async () => session("cancelled"),
      accountLogin: () =>
        new Promise<LoginAnswer>((resolve) => (late = resolve)),
    }),
  );

  await click("Add an account");
  await act(() => vi.advanceTimersByTimeAsync(2_100));
  await click("Cancel");
  await click("Add an account");
  await act(async () => late(session("succeeded")));

  expect(screen.getByText("CD-34")).toBeDefined();
});

test("reads the accounts again once a sign-in is given up", async () => {
  let ended: (answer: LoginAnswer) => void = () => {};
  const listAccounts = vi.fn(async (harness: string) =>
    harness === "claude-code" ? read([account()]) : none,
  );
  await show(
    core([], {
      listAccounts,
      startAccountLogin: async () => pasting,
      cancelAccountLogin: () =>
        new Promise<LoginAnswer>((resolve) => (ended = resolve)),
    }),
  );

  await click("Add an account");
  await click("Cancel");
  const before = listAccounts.mock.calls.length;
  await act(async () => ended(session("cancelled")));

  // Each engine once.
  expect(listAccounts.mock.calls.length).toBe(before + ENGINES.length);
});

test("says in one line that a folder did not open", async () => {
  await show(
    core([account()], {
      leftRecords: async () => [{ folder: "/home/sam/.claude", unknown: 2 }],
      openLeftRecords: async () => {
        throw new Error("no opener");
      },
    }),
  );

  await click("Open the records that could not be moved");

  expect(screen.getByRole("alert").textContent).toBe(
    "Could not open the folder.",
  );
});

test("says it is checking while Claude Code is being looked for", async () => {
  const missing = {
    state: LoginState.LoginRead,
    login: { harness: "claude-code", state: "notInstalled" },
    detail: "",
  };
  let answer: (read: typeof missing) => void = () => {};
  let reads = 0;
  await show(
    core([account({ state: "missing" })], {
      login: () =>
        ++reads === 1
          ? Promise.resolve(missing)
          : new Promise<typeof missing>((resolve) => (answer = resolve)),
    }),
  );

  await click("Check again");
  const checking = screen.getByRole("button", { name: "Checking…" });
  expect((checking as HTMLButtonElement).disabled).toBe(true);

  await act(async () => answer(missing));
  expect(screen.getByRole("button", { name: "Check again" })).toBeDefined();
});

test("a sign-in the installed Claude Code does not offer says so in one line", async () => {
  await show(
    core([account({ state: "missing" })], {
      startAccountLogin: async (_harness, _account, method) =>
        method ? session("failed", { reason: "unsupported" }) : pasting,
      cancelAccountLogin: async () => session("cancelled"),
    }),
  );
  await click("Sign in");
  await click("Sign in with a Claude Console account");
  expect(screen.getByRole("alert").textContent).toBe(
    "This sign-in cannot be used now",
  );
});

test("a Console account left alone waits for the person to choose it", async () => {
  const use = vi.fn(async () => read([account({ method: "console" })]));
  const place = core([account({ method: "console", inUse: false })]);
  await show({
    ...place,
    accountSwitching: {
      auto: async () => ({ claude: false, codex: false }),
      setAuto: async () => {},
      settle: async () => {},
      use,
    },
  });
  await click("Switch");
  expect(use).toHaveBeenCalledWith("claude-code", "default");
});

test("a sign-in in the browser offers the code where the browser does not do it", async () => {
  const browser = session("waitingForCode", { url: "https://auth.example/c" });
  // The daemon runs one sign-in of an engine at a time.
  const startAccountLogin = vi
    .fn<() => Promise<LoginAnswer>>()
    .mockResolvedValueOnce(browser)
    .mockResolvedValueOnce({ ...browser, state: LoginState.LoginBusy })
    .mockResolvedValue(browser);
  const cancelAccountLogin = vi.fn(async () => session("cancelled"));
  await show(
    stubCore({
      listAccounts: async (harness: string) =>
        harness === "codex" ? read([account({ state: "missing" })]) : none,
      startAccountLogin,
      cancelAccountLogin,
    }),
  );

  await click("Sign in");
  await click("Use a code instead");

  expect(cancelAccountLogin).toHaveBeenCalledWith("codex");
  expect(startAccountLogin).toHaveBeenCalledTimes(3);
  expect(startAccountLogin).toHaveBeenLastCalledWith(
    "codex",
    "default",
    "code",
  );
});

test("Claude's sign-in offers no code in its place", async () => {
  await show(
    core([account({ state: "missing" })], {
      startAccountLogin: async () => pasting,
    }),
  );

  await click("Sign in");

  expect(
    screen.queryByRole("button", { name: "Use a code instead" }),
  ).toBeNull();
});

// The catalog of a PC whose Codex lacks these commands.
const lacking = (missing: string[], elsewhere = false) =>
  catalog.map((each) =>
    each.id === "codex"
      ? { ...each, installed: missing.length === 0, missing, elsewhere }
      : each,
  );
const signedOutOfCodex = (over: Partial<Core>) =>
  core([], {
    listAccounts: async (harness: string) =>
      harness === "codex" ? read([account({ state: "missing" })]) : none,
    ...over,
  });

test.each([
  [
    ["codex", "codex-acp"],
    false,
    "Codex isn’t installed on this PC.",
    "sudo npm install -g @openai/codex @agentclientprotocol/codex-acp",
  ],
  [
    ["codex-acp"],
    false,
    "Codex isn’t installed on this PC.",
    "sudo npm install -g @agentclientprotocol/codex-acp",
  ],
  [
    ["codex", "codex-acp"],
    true,
    "Codex isn’t where garam’s bots can use it on this PC.",
    "sudo npm install -g @openai/codex @agentclientprotocol/codex-acp",
  ],
])(
  "shows how to install what of Codex is lacked (%j, elsewhere %s)",
  async (missing, elsewhere, about, command) => {
    await show(
      signedOutOfCodex({ engines: async () => lacking(missing, elsewhere) }),
    );

    expect(screen.getByText(about)).toBeDefined();
    expect(screen.getByText(command)).toBeDefined();
    expect(screen.queryByRole("button", { name: "Sign in" })).toBeNull();
  },
);

test("offers Codex's sign-in once it is installed, without what one said before", async () => {
  let missing: string[] = [];
  const one = signedOutOfCodex({
    engines: async () => lacking(missing),
    startAccountLogin: async () => {
      throw new Error("500");
    },
  });
  const page = (key: string) => (
    <AccountsProvider core={one}>
      <AiAccounts key={key} core={one} />
    </AccountsProvider>
  );
  const { rerender } = render(page("first"));
  await act(async () => {});
  await click("Sign in");
  expect(screen.getByRole("alert")).toBeDefined();
  // Removed since: the page opened again says so.
  missing = ["codex"];
  rerender(page("again"));
  await act(async () => {});

  missing = [];
  await click("Check again");

  expect(screen.getByRole("button", { name: "Sign in" })).toBeDefined();
  expect(screen.queryByRole("alert")).toBeNull();
});

test("says a sign-in failed for want of Codex on this PC", async () => {
  await show(
    signedOutOfCodex({
      startAccountLogin: async () => ({
        state: LoginState.LoginRead,
        detail: "",
        login: {
          harness: "codex",
          state: "notInstalled",
          session: { id: "s1", state: "failed" },
        } as never,
      }),
    }),
  );

  await click("Sign in");

  expect(screen.getByRole("alert").textContent).toBe(
    "Codex isn’t installed on this PC.",
  );
});

test("says Claude Code is lacked before anyone asked the daemon, until it is installed", async () => {
  let installed = false;
  await show(
    core([account({ state: "missing" })], {
      engines: async () =>
        catalog.map((each) =>
          each.id === "claude-code"
            ? { ...each, installed, missing: installed ? [] : ["claude"] }
            : each,
        ),
    }),
  );

  expect(
    screen.getByText("Claude Code isn’t installed on this PC."),
  ).toBeDefined();
  expect(
    screen.getByText("curl -fsSL https://claude.ai/install.sh | bash"),
  ).toBeDefined();
  expect(screen.queryByRole("button", { name: "Sign in" })).toBeNull();

  installed = true;
  await click("Check again");

  expect(screen.getByRole("button", { name: "Sign in" })).toBeDefined();
  expect(screen.queryByRole("button", { name: "Check again" })).toBeNull();
});

// The list with a spy where the help page is opened from.
async function helped(one: Core) {
  const open = vi.fn();
  render(
    <HelpOpener.Provider value={open}>
      <AccountsProvider core={one}>
        <AiAccounts core={one} />
      </AccountsProvider>
    </HelpOpener.Provider>,
  );
  await act(async () => {});
  return open;
}

test("offers help beside a sign-in that failed", async () => {
  const open = await helped(
    core([account({ state: "missing" })], {
      startAccountLogin: async () => session("failed"),
      cancelAccountLogin: async () => session("cancelled"),
    }),
  );
  await click("Sign in");

  await click("Get help");

  expect(open).toHaveBeenCalledWith("ai-sign-in");
});

test("offers help with a code beside a code that did not work", async () => {
  const open = await helped(
    core([account()], {
      startAccountLogin: async () => pasting,
      answerAccountLogin: async () => session("failed"),
    }),
  );
  await click("Add an account");
  fireEvent.paste(screen.getByLabelText("Paste the code"), {
    clipboardData: { getData: () => "abc" },
  });
  await act(async () => {});

  await click("Get help");

  expect(open).toHaveBeenCalledWith("ai-sign-in-code");
});

test("says an old Claude Code needs an update, as chat does", async () => {
  await helped(
    core([account({ state: "missing" })], {
      login: async () => ({
        state: LoginState.LoginRead,
        login: { harness: "claude-code", state: "unsupported" },
        detail: "",
      }),
    }),
  );

  expect(screen.getByText("Claude Code needs an update")).toBeDefined();
});

test("says so too of a sign-in an old Claude Code refused", async () => {
  await helped(
    core([account({ state: "missing" })], {
      startAccountLogin: async () =>
        session("failed", { reason: "unsupported" }),
      cancelAccountLogin: async () => session("cancelled"),
    }),
  );

  await click("Sign in");

  expect(screen.getByText("Claude Code needs an update")).toBeDefined();
  expect(screen.getByRole("alert").textContent).toBe(
    "This sign-in cannot be used now",
  );
  expect(screen.queryByRole("button", { name: "Get help" })).toBeNull();
});

test("has a Mac fetch the engine it lacks, and signs in to it after", async () => {
  let installed = false;
  const startAccountLogin = vi.fn(async () => ({}) as never);
  await show(
    core([account({ state: "missing" })], {
      startAccountLogin,
      engines: async () =>
        catalog.map((each) => ({
          ...each,
          fetched: true,
          installed: each.id === "claude-code" ? installed : true,
        })),
      engineFetches: async () => [
        {
          harness: "claude-code",
          installed,
          size: 200_000_000,
          fetching: false,
          done: 0,
          failure: "",
          maker: "Anthropic",
          license: "Their terms",
          terms: "https://example.com/terms",
        },
      ],
      fetchEngine: async () => {
        installed = true;
      },
    }),
  );
  expect(screen.queryByRole("button", { name: "Sign in" })).toBeNull();

  await click("Download");
  await screen.findByText("Downloaded. Sign in so your bots can use it.");
  await click("Sign in");
  expect(startAccountLogin).toHaveBeenCalledWith("claude-code", "default");
});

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
} from "./place";
import type { ShownAccount } from "./signIns";
import { AccountsProvider, SignInNeeded } from "./SignIns";
import { stubCore } from "./stubCore";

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
      { accountSwitching: { use, auto: async () => false, setAuto: vi.fn() } },
    ),
  );

  expect(screen.getByText("In use")).toBeDefined();
  expect(screen.getByText("57%")).toBeDefined();
  expect(screen.getByText(/^Back at /)).toBeDefined();
  expect(screen.queryByText("99%")).toBeNull();
  expect(screen.getAllByRole("meter")).toHaveLength(3);

  await click("Switch");
  expect(use).toHaveBeenCalledWith("claude-code", "b");
});

test("asks once before moving on by itself, then offers the order", async () => {
  const setAuto = vi.fn(async () => {});
  const orderAccounts = vi.fn(async () => read([second, account()]));
  await show(
    core([account(), second], {
      orderAccounts,
      accountSwitching: { auto: async () => false, setAuto },
    }),
  );

  fireEvent.click(screen.getByRole("switch"));
  await act(async () => {});
  expect(setAuto).not.toHaveBeenCalled();
  await click("Turn on");
  expect(setAuto).toHaveBeenCalledWith(true);

  cleanup();
  await show(
    core([account(), second], {
      orderAccounts,
      accountSwitching: { auto: async () => true, setAuto },
    }),
  );
  fireEvent.keyDown(
    screen.getByRole("button", { name: "Move sam@example.com" }),
    { key: "ArrowDown" },
  );
  await act(async () => {});
  expect(orderAccounts).toHaveBeenCalledWith("claude-code", ["b", "default"]);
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

test("shows the records that were not moved only where there are some", async () => {
  await show(
    core([account()], {
      leftRecords: async (harness: string) =>
        harness === "claude-code"
          ? [{ folder: "/home/sam/.claude", unknown: 2 }]
          : [],
    }),
  );

  await click("Some records could not be moved");

  expect(screen.getByText("/home/sam/.claude")).toBeDefined();
  expect(screen.getByText("Records of no one bot: 2")).toBeDefined();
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

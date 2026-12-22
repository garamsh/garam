import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { AiAccounts, AiSettings } from "./AiAccounts";
import {
  type AccountsAnswer,
  AccountsState,
  type EngineAccount,
  type LoginAnswer,
  LoginState,
} from "./place";
import { stubCore } from "./stubCore";

afterEach(cleanup);

const account = (over: Partial<EngineAccount>): EngineAccount => ({
  id: "default",
  label: "Owner",
  kind: "subscription",
  state: "ready",
  ...over,
});
const read = (accounts: EngineAccount[]): AccountsAnswer => ({
  state: AccountsState.AccountsRead,
  accounts,
  detail: "",
});

// A core whose codex has these accounts and opencode has none.
function core(accounts: EngineAccount[], over = {}) {
  return stubCore({
    engines: async () => [
      {
        id: "claude-code",
        name: "Claude Code",
        signIn: { kind: "place", command: "" },
      } as never,
      {
        id: "codex",
        name: "Codex",
        signIn: { kind: "command", command: "codex login" },
      } as never,
      {
        id: "opencode",
        name: "OpenCode",
        signIn: { kind: "command", command: "opencode auth login" },
      } as never,
    ],
    listAccounts: async (harness) =>
      harness === "codex"
        ? read(accounts)
        : { state: AccountsState.AccountsNone, accounts: [], detail: "" },
    ...over,
  });
}

test("lists an engine's accounts with their states and shows a resting one's time", async () => {
  const restUntil = new Date(2030, 0, 1, 15, 4).toISOString();
  render(
    <AiAccounts
      core={core([
        account({}),
        account({ id: "b", label: "Work", state: "resting", restUntil }),
        account({ id: "c", label: "Old", state: "expired", kind: "apiKey" }),
      ])}
    />,
  );

  expect(await screen.findByText("Codex")).toBeDefined();
  expect(screen.getByText("Work")).toBeDefined();
  expect(screen.getByText(/Resting, resumes 15:04/)).toBeDefined();
  expect(screen.getByText(/API key · Expired/)).toBeDefined();
  expect(screen.queryByText("OpenCode")).toBeNull();
});

test("moves an account down by sending the whole order", async () => {
  const orderAccounts = vi.fn(async () =>
    read([account({ id: "b", label: "Work" }), account({})]),
  );
  render(
    <AiAccounts
      core={core([account({}), account({ id: "b", label: "Work" })], {
        orderAccounts,
      })}
    />,
  );

  await screen.findByText("Work");
  fireEvent.click(screen.getAllByRole("button", { name: "Move down" })[0]);

  await waitFor(() =>
    expect(orderAccounts).toHaveBeenCalledWith("codex", ["b", "default"]),
  );
  await waitFor(() =>
    expect(screen.getAllByRole("listitem")[0].textContent).toContain("Work"),
  );
});

test("renames an account", async () => {
  const renameAccount = vi.fn(async () => read([account({ label: "Mine" })]));
  render(<AiAccounts core={core([account({})], { renameAccount })} />);

  await screen.findByText("Owner");
  fireEvent.click(screen.getByRole("button", { name: "Rename" }));
  fireEvent.change(screen.getByLabelText("Account name"), {
    target: { value: "Mine" },
  });
  fireEvent.click(screen.getByRole("button", { name: "Save" }));

  await waitFor(() =>
    expect(renameAccount).toHaveBeenCalledWith("codex", "default", "Mine"),
  );
  expect(await screen.findByText("Mine")).toBeDefined();
});

test("removes an account other than the default one after a second click", async () => {
  const removeAccount = vi.fn(async () => read([account({})]));
  render(
    <AiAccounts
      core={core([account({}), account({ id: "b", label: "Work" })], {
        removeAccount,
      })}
    />,
  );

  await screen.findByText("Work");
  // The engine's own login has no remove button.
  expect(screen.getAllByRole("button", { name: "Remove" })).toHaveLength(1);
  fireEvent.click(screen.getByRole("button", { name: "Remove" }));
  expect(removeAccount).not.toHaveBeenCalled();
  fireEvent.click(screen.getByRole("button", { name: "Remove for good" }));

  await waitFor(() => expect(removeAccount).toHaveBeenCalledWith("codex", "b"));
  await waitFor(() => expect(screen.queryByText("Work")).toBeNull());
});

test("the remove confirmation says Bots move on, and can be cancelled", async () => {
  const removeAccount = vi.fn();
  render(
    <AiAccounts
      core={core([account({}), account({ id: "b", label: "Work" })], {
        removeAccount,
      })}
    />,
  );

  await screen.findByText("Work");
  fireEvent.click(screen.getByRole("button", { name: "Remove" }));
  expect(screen.getByText(/moves on to the next one/)).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "Cancel" }));

  expect(screen.queryByText(/moves on to the next one/)).toBeNull();
  expect(removeAccount).not.toHaveBeenCalled();
});

test("a refused rename keeps the form open and shows why", async () => {
  const renameAccount = vi.fn(async () => {
    throw new Error("a label is one line");
  });
  render(<AiAccounts core={core([account({})], { renameAccount })} />);

  await screen.findByText("Owner");
  fireEvent.click(screen.getByRole("button", { name: "Rename" }));
  fireEvent.change(screen.getByLabelText("Account name"), {
    target: { value: "Mine" },
  });
  fireEvent.click(screen.getByRole("button", { name: "Save" }));

  expect(
    (await screen.findAllByText(/a label is one line/)).length,
  ).toBeGreaterThan(0);
  expect(screen.getByLabelText("Account name")).toBeDefined();
});

test("a second reorder waits for the first one's answer", async () => {
  let answer: (list: AccountsAnswer) => void = () => {};
  const orderAccounts = vi.fn(
    () => new Promise<AccountsAnswer>((resolve) => (answer = resolve)),
  );
  render(
    <AiAccounts
      core={core([account({}), account({ id: "b", label: "Work" })], {
        orderAccounts,
      })}
    />,
  );

  await screen.findByText("Work");
  fireEvent.click(screen.getAllByRole("button", { name: "Move down" })[0]);

  await waitFor(() =>
    expect(
      screen
        .getAllByRole("button", { name: /Move (up|down)/ })
        .every((b) => (b as HTMLButtonElement).disabled),
    ).toBe(true),
  );
  answer(read([account({ id: "b", label: "Work" }), account({})]));
  await waitFor(() =>
    expect(
      (
        screen.getAllByRole("button", {
          name: "Move down",
        })[0] as HTMLButtonElement
      ).disabled,
    ).toBe(false),
  );
  expect(orderAccounts).toHaveBeenCalledTimes(1);
});

// A core whose Claude Code has these accounts, which the app signs in.
function claudeCore(accounts: EngineAccount[], over = {}) {
  return core([], {
    listAccounts: async (harness: string) =>
      harness === "claude-code"
        ? read(accounts)
        : { state: AccountsState.AccountsNone, accounts: [], detail: "" },
    ...over,
  });
}

// The daemon's answer to a sign-in whose session is in state.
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

test("adds an account: starts the session as new, opens the address and shows the one-time code", async () => {
  const startAccountLogin = vi.fn(async () =>
    session("waitingForCode", {
      url: "https://auth.example/device",
      userCode: "ABCD-1234",
    }),
  );
  const openLink = vi.fn();
  render(
    <AiAccounts
      core={claudeCore([account({})], { startAccountLogin, openLink })}
    />,
  );

  await screen.findByText("Owner");
  fireEvent.click(screen.getByRole("button", { name: "Add an account" }));

  expect(await screen.findByText("ABCD-1234")).toBeDefined();
  expect(startAccountLogin).toHaveBeenCalledWith("claude-code", "new");
  expect(openLink).toHaveBeenCalledWith("https://auth.example/device");
  expect(screen.queryByLabelText("Code from the sign-in page")).toBeNull();
});

test("signs an expired account in again by its id and reads the list when it succeeds", async () => {
  const startAccountLogin = vi.fn(async () =>
    session("waitingForCode", { url: "https://auth.example/a", userCode: "X" }),
  );
  const accountLogin = vi.fn(async () => session("succeeded"));
  let listed = 0;
  const listAccounts = vi.fn(async (harness: string) => {
    if (harness !== "claude-code")
      return { state: AccountsState.AccountsNone, accounts: [], detail: "" };
    listed++;
    return listed === 1
      ? read([account({ id: "c", label: "Old", state: "expired" })])
      : read([account({ id: "c", label: "Old" })]);
  });
  vi.useFakeTimers({ shouldAdvanceTime: true });
  try {
    render(
      <AiAccounts
        core={core([], { startAccountLogin, accountLogin, listAccounts })}
      />,
    );

    await screen.findByText("Old");
    expect(
      screen.queryByRole("button", { name: "Sign in again" }),
    ).not.toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Sign in again" }));
    await screen.findByRole("group", { name: "Account sign-in" });
    expect(startAccountLogin).toHaveBeenCalledWith("claude-code", "c");

    await vi.advanceTimersByTimeAsync(2_100);
    expect(await screen.findByText("The account is signed in.")).toBeDefined();
    await waitFor(() =>
      expect(
        screen.queryByRole("button", { name: "Sign in again" }),
      ).toBeNull(),
    );
  } finally {
    vi.useRealTimers();
  }
});

test("a sign-in without a device code takes the pasted code once and forgets it", async () => {
  const startAccountLogin = async () =>
    session("waitingForCode", { url: "https://auth.example/p" });
  const answerAccountLogin = vi.fn(async () => session("verifying"));
  render(
    <AiAccounts
      core={claudeCore([account({})], {
        startAccountLogin,
        answerAccountLogin,
      })}
    />,
  );

  await screen.findByText("Owner");
  fireEvent.click(screen.getByRole("button", { name: "Add an account" }));
  const field = await screen.findByLabelText<HTMLInputElement>(
    "Code from the sign-in page",
  );
  fireEvent.change(field, { target: { value: " pasted-code " } });
  fireEvent.click(screen.getByRole("button", { name: "Sign in" }));

  await screen.findByText("Checking the sign-in…");
  expect(answerAccountLogin).toHaveBeenCalledWith(
    "claude-code",
    "s1",
    "pasted-code",
  );
  expect(screen.queryByDisplayValue("pasted-code")).toBeNull();
});

test("says why a daemon cannot sign another account in", async () => {
  const cancelAccountLogin = vi.fn(async () => session("cancelled"));
  const startAccountLogin = vi.fn(async () => ({
    state: LoginState.LoginDaemonOlder,
    detail: "",
  }));
  render(
    <AiAccounts
      core={claudeCore([account({})], {
        startAccountLogin,
        cancelAccountLogin,
      })}
    />,
  );

  await screen.findByText("Owner");
  fireEvent.click(screen.getByRole("button", { name: "Add an account" }));
  expect(
    await screen.findByText(/too old to sign in another account/),
  ).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "Close" }));

  expect(screen.getByRole("button", { name: "Add an account" })).toBeDefined();
  expect(cancelAccountLogin).not.toHaveBeenCalled();
});

test("cancelling a running sign-in tells the daemon and closes the panel", async () => {
  const startAccountLogin = async () =>
    session("waitingForCode", { url: "https://auth.example/p", userCode: "Z" });
  const cancelAccountLogin = vi.fn(async () => session("cancelled"));
  render(
    <AiAccounts
      core={claudeCore([account({})], {
        startAccountLogin,
        cancelAccountLogin,
      })}
    />,
  );

  await screen.findByText("Owner");
  fireEvent.click(screen.getByRole("button", { name: "Add an account" }));
  await screen.findByText("Z");
  fireEvent.click(screen.getByRole("button", { name: "Cancel" }));

  expect(cancelAccountLogin).toHaveBeenCalledWith("claude-code");
  expect(screen.getByRole("button", { name: "Add an account" })).toBeDefined();
});

test("offers no sign-in for an engine signed in with its own command, and tells the command", async () => {
  render(
    <AiAccounts
      core={core([account({ id: "c", label: "Old", state: "expired" })])}
    />,
  );

  await screen.findByText("Old");

  expect(screen.queryByRole("button", { name: "Add an account" })).toBeNull();
  expect(screen.queryByRole("button", { name: "Sign in again" })).toBeNull();
  expect(
    screen.getByText(
      /sign in on this PC with “codex login”\. Every bot on this engine runs on that login\./,
    ),
  ).toBeDefined();
});

test("shows the daemon's own message under a label, not as our words", async () => {
  const startAccountLogin = async () =>
    session("failed", { message: "provider said no" });
  render(
    <AiAccounts core={claudeCore([account({})], { startAccountLogin })} />,
  );

  await screen.findByText("Owner");
  fireEvent.click(screen.getByRole("button", { name: "Add an account" }));

  expect(
    await screen.findByText("The daemon says: provider said no"),
  ).toBeDefined();
  expect(screen.getByText("The sign-in failed. Start again.")).toBeDefined();
});

// A service that is off is said once, by the Claude login above the
// engines, and not again under each; the control is another failure,
// which each engine still shows.
test("leaves a service that is off to the login above, and shows other failures", async () => {
  const off = Object.assign(new Error("reach the daemon: connect: refused"), {
    cause: { code: "place.unreachable" },
  });
  render(
    <AiAccounts
      core={core([], {
        listAccounts: async () => {
          throw off;
        },
      })}
    />,
  );

  await waitFor(() =>
    expect(screen.queryByRole("heading", { name: "Codex" })).toBeNull(),
  );
  expect(screen.queryByRole("alert")).toBeNull();
  cleanup();

  render(
    <AiAccounts
      core={core([], {
        listAccounts: async () => {
          throw new Error("the order names an account twice");
        },
      })}
    />,
  );

  expect(
    await screen.findAllByText("the order names an account twice"),
  ).toHaveLength(3);
});

test("calls a Claude account with no login not signed in, and offers to sign it in", async () => {
  render(<AiAccounts core={claudeCore([account({ state: "missing" })])} />);

  expect(await screen.findByText(/Not signed in/)).toBeDefined();
  expect(screen.queryByText(/Ready/)).toBeNull();
  expect(
    screen.getByRole("button", { name: "Sign in to Claude" }),
  ).toBeDefined();
});

test("shows no Claude account or sign-in on a PC without Claude Code", async () => {
  const login = vi.fn(async () => ({
    state: LoginState.LoginRead,
    login: { harness: "claude-code", state: "notInstalled" },
    detail: "",
  }));
  render(
    <AiAccounts
      core={claudeCore([account({ state: "missing" })], { login })}
    />,
  );

  await waitFor(() =>
    expect(screen.queryByRole("button", { name: "Add an account" })).toBeNull(),
  );
  await act(async () => {});
  expect(screen.queryByText("Owner")).toBeNull();
});

test("lists the accounts once a check finds Claude Code installed", async () => {
  let state = "notInstalled";
  const login = async () => ({
    state: LoginState.LoginRead,
    login: { harness: "claude-code", state },
    detail: "",
  });
  render(<AiSettings core={claudeCore([account({})], { login })} />);
  const check = await screen.findByRole("button", { name: "Check again" });
  await act(async () => {});
  expect(screen.queryByText("Owner")).toBeNull();

  state = "loggedIn";
  fireEvent.click(check);

  expect(await screen.findByText("Owner")).toBeDefined();
});

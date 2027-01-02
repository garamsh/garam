import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { ClaudeLogin } from "./ClaudeLogin";
import { LanguageProvider } from "../i18n";
import {
  type Core,
  type Login,
  type LoginAnswer,
  type LoginSession,
  ListingState,
  LoginState,
} from "../core/place";
import { PlaceStateContext } from "../computer/PlaceState";
import { stubAccount } from "../testing/stubAccount";
import { stubHub } from "../testing/stubHub";
import { stubOrganization } from "../testing/stubOrganization";
import { stubRegisteredBots } from "../testing/stubRegisteredBots";
import { stubLogin } from "../testing/stubLogin";
import { catalog, stubSettings } from "../testing/stubSettings";

afterEach(() => {
  cleanup();
  localStorage.clear();
});

const URL = "https://claude.example/oauth/authorize?state=1";
const CONSOLE_URL = "https://platform.claude.com/oauth/authorize?state=s2";
const AT = "2026-12-11T09:00:00Z";

// The daemon's answer that reads a login, missing unless over says.
const read = (over: Partial<Login>): LoginAnswer => ({
  state: LoginState.LoginRead,
  login: { harness: "claude-code", state: "missing", ...over },
  detail: "",
});

// The sign-in s1, in the state over says or waitingForCode. It takes a
// pasted code only when over marks takesCode: a session that takes none
// (LOGIN-10's device sign-in) carries no member.
const session = (over: Partial<LoginSession>): LoginSession => ({
  id: "s1",
  state: "waitingForCode",
  createdAt: AT,
  updatedAt: AT,
  ...over,
});

const missing = read({});

const coreOf = (login: Partial<Core>): Core =>
  ({
    ...stubAccount,
    ...stubHub,
    ...stubOrganization,
    ...stubRegisteredBots,
    ...stubLogin,
    ...stubSettings,
    openLink: vi.fn(),
    ...login,
  }) as Core;

test("signs the bots in with the code the person pastes, and forgets it", async () => {
  const answerLogin = vi.fn(async (): Promise<LoginAnswer> =>
    read({
      state: "loggedIn",
      account: "sam@example.com",
      session: session({ state: "succeeded" }),
    }),
  );
  const core = coreOf({
    login: async () => missing,
    startLogin: async () =>
      read({ session: session({ url: URL, expiresAt: AT, takesCode: true }) }),
    answerLogin,
  });
  render(<ClaudeLogin core={core} always />);

  fireEvent.click(
    await screen.findByRole("button", { name: "Sign in to Claude" }),
  );
  const field = await screen.findByLabelText("Code from Claude");
  expect(core.openLink).toHaveBeenCalledWith(URL);
  fireEvent.change(field, { target: { value: " pasted-code#1 " } });
  fireEvent.click(screen.getByRole("button", { name: "Sign in" }));

  expect(answerLogin).toHaveBeenCalledWith("s1", "pasted-code#1");
  expect(await screen.findByText("Signed in as sam@example.com.")).toBeTruthy();
  expect(screen.queryByLabelText("Code from Claude")).toBeNull();
  expect(document.body.innerHTML).not.toContain("pasted-code");
});

test.each([
  [
    "codeRefused",
    "Claude didn’t take that code. Sign in again and paste the new one.",
  ],
  ["timedOut", "The sign-in didn’t finish in time. Sign in again."],
  ["unsupported", "This sign-in cannot be used now"],
  [undefined, "The sign-in failed. Start again."],
])("says in its own words why a sign-in failed: %s", async (reason, words) => {
  const core = coreOf({
    login: async () =>
      read({ session: session({ url: URL, takesCode: true }) }),
    answerLogin: async () =>
      read({
        session: session({
          state: "failed",
          reason,
          message: "the harness refused the code",
        }),
      }),
  });
  render(<ClaudeLogin core={core} always />);

  fireEvent.change(await screen.findByLabelText("Code from Claude"), {
    target: { value: "wrong" },
  });
  fireEvent.click(screen.getByRole("button", { name: "Sign in" }));

  expect(await screen.findByText(words)).toBeTruthy();
  expect(document.body.textContent).not.toContain("the harness");
  expect(
    screen.getByRole("button", { name: "Sign in to Claude" }),
  ).toBeTruthy();
});

test("a sign-in under way becomes one to a Claude Console account", async () => {
  let runs = true;
  const cancelLogin = vi.fn(async (): Promise<LoginAnswer> => {
    runs = false;
    return missing;
  });
  const startAccountLogin = vi.fn(async (): Promise<LoginAnswer> =>
    runs
      ? { state: LoginState.LoginBusy, detail: "" }
      : read({ session: session({ url: CONSOLE_URL, takesCode: true }) }),
  );
  const answerLogin = vi.fn(async (): Promise<LoginAnswer> =>
    read({ session: session({ state: "failed", reason: "codeRefused" }) }),
  );
  const startLogin = vi.fn(async () => missing);
  const core = coreOf({
    login: async () =>
      read({ session: session({ url: URL, takesCode: true }) }),
    cancelLogin,
    startAccountLogin,
    answerLogin,
    startLogin,
  });
  render(<ClaudeLogin core={core} always />);
  expect(await screen.findByText("You pay for what you use")).toBeTruthy();
  const toConsole = { name: "Sign in with a Claude Console account" };

  fireEvent.click(await screen.findByRole("button", toConsole));

  await waitFor(() => expect(core.openLink).toHaveBeenCalledWith(CONSOLE_URL));
  expect(cancelLogin).toHaveBeenCalledTimes(1);
  expect(startAccountLogin).toHaveBeenCalledWith(
    "claude-code",
    "default",
    "console",
  );
  expect(screen.queryByRole("button", toConsole)).toBeNull();

  // A wrong code keeps the kind of account the person chose.
  startAccountLogin.mockClear();
  fireEvent.change(screen.getByLabelText("Code from Claude"), {
    target: { value: "wrong" },
  });
  fireEvent.click(screen.getByRole("button", { name: "Sign in" }));
  fireEvent.click(
    await screen.findByRole("button", { name: "Sign in to Claude" }),
  );
  await screen.findByLabelText("Code from Claude");
  expect(startAccountLogin).toHaveBeenCalledWith(
    "claude-code",
    "default",
    "console",
  );
  expect(startLogin).not.toHaveBeenCalled();

  fireEvent.click(
    screen.getByRole("button", { name: "Sign in with a Claude subscription" }),
  );
  await waitFor(() => expect(startLogin).toHaveBeenCalledTimes(1));
});

test("an older daemon keeps the sign-in that runs, and the person is told", async () => {
  const cancelLogin = vi.fn(async (): Promise<LoginAnswer> => missing);
  const core = coreOf({
    login: async () =>
      read({ session: session({ url: URL, takesCode: true }) }),
    cancelLogin,
    startAccountLogin: async () => ({
      state: LoginState.LoginDaemonOlder,
      detail: "",
    }),
  });
  render(<ClaudeLogin core={core} always />);

  fireEvent.click(
    await screen.findByRole("button", {
      name: "Sign in with a Claude Console account",
    }),
  );

  expect((await screen.findByRole("alert")).textContent).toBe(
    "Update garam-bot on this PC to sign in with a Console account.",
  );
  expect(cancelLogin).not.toHaveBeenCalled();
  expect(screen.getByLabelText("Code from Claude")).toBeTruthy();
});

test("cancels a sign-in that waits for its code", async () => {
  const cancelLogin = vi.fn(async (): Promise<LoginAnswer> =>
    read({ session: session({ state: "cancelled" }) }),
  );
  const core = coreOf({
    login: async () =>
      read({ session: session({ url: URL, takesCode: true }) }),
    cancelLogin,
  });
  render(<ClaudeLogin core={core} always />);

  fireEvent.click(await screen.findByRole("button", { name: "Cancel" }));

  expect(await screen.findByText("The sign-in was cancelled.")).toBeTruthy();
  expect(cancelLogin).toHaveBeenCalled();
});

test("tells the person to finish in the browser when the session takes no code", async () => {
  const core = coreOf({
    login: async () => read({ session: session({ url: URL }) }),
  });
  render(<ClaudeLogin core={core} always />);

  expect(
    await screen.findByText("Finish the sign-in in the browser"),
  ).toBeTruthy();
  expect(screen.queryByLabelText("Code from Claude")).toBeNull();
  expect(
    screen.getByRole("button", { name: "Open the sign-in page again" }),
  ).toBeTruthy();
  expect(screen.getByRole("button", { name: "Cancel" })).toBeTruthy();
});

test("the sign-in that takes no code is in Korean", async () => {
  const core = coreOf({
    language: async () => "ko",
    login: async () => read({ session: session({ url: URL }) }),
  });
  render(
    <LanguageProvider core={core}>
      <ClaudeLogin core={core} always />
    </LanguageProvider>,
  );

  expect(
    await screen.findByText("브라우저에서 로그인을 마치세요"),
  ).toBeTruthy();
  expect(screen.queryByLabelText("Claude에서 받은 코드")).toBeNull();
});

test.each([
  [LoginState.LoginDaemonOlder, "too old to sign bots in"],
  [LoginState.LoginNone, "sign in under AI accounts in Settings"],
] as const)(
  "says why no bot can be signed in where the daemon answers %s",
  async (state, why) => {
    const core = coreOf({ login: async () => ({ state, detail: "x" }) });
    render(<ClaudeLogin core={core} always />);

    expect(await screen.findByText(new RegExp(why))).toBeTruthy();
    expect(screen.queryByRole("alert")).toBeNull();
    expect(screen.queryByRole("button")).toBeNull();
  },
);

// The daemon's message of a login it could not check tells how it
// checks, which the person cannot act on; the step says it plainly.
test("says plainly that the sign-in could not be checked", async () => {
  const core = coreOf({
    login: async () =>
      read({
        state: "unknown",
        message: "the daemon does not read the login",
      }),
  });
  render(<ClaudeLogin core={core} always />);

  expect(await screen.findByText("Couldn’t check the sign-in.")).toBeTruthy();
  expect(screen.queryByText(/does not read the login/)).toBeNull();
});

// A daemon that does not answer is worded by its code, not by the
// core's text with the socket in it, and read again once the window
// finds the service running.
test("words a service that is off, and reads again once it runs", async () => {
  const off = Object.assign(
    new Error("reach the daemon: connect: no such file or directory"),
    { cause: { code: "place.unreachable" } },
  );
  const login = vi.fn<Core["login"]>(async () => {
    throw off;
  });
  const core = coreOf({ login });
  const { rerender } = render(
    <PlaceStateContext.Provider value={ListingState.ListingDown}>
      <ClaudeLogin core={core} always />
    </PlaceStateContext.Provider>,
  );

  expect(
    await screen.findByText("The garam bot service on this PC isn’t running."),
  ).toBeTruthy();
  expect(screen.queryByText(/connect:/)).toBeNull();

  login.mockImplementation(async () => read({ state: "loggedIn" }));
  rerender(
    <PlaceStateContext.Provider value={ListingState.ListingRead}>
      <ClaudeLogin core={core} always />
    </PlaceStateContext.Provider>,
  );

  expect(await screen.findByText("Signed in.")).toBeTruthy();
});

test("says Claude Code is not installed and offers no sign-in that would fail", async () => {
  const openLink = vi.fn();
  const core = coreOf({
    openLink,
    login: async () => read({ state: "notInstalled" }),
  });
  render(<ClaudeLogin core={core} always />);

  await screen.findByText("Claude Code isn’t installed on this PC.");
  expect(
    screen.queryByRole("button", { name: "Sign in to Claude" }),
  ).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "Installation guide" }));
  expect(openLink).toHaveBeenCalledWith(
    "https://code.claude.com/docs/en/setup",
  );
});

test("copies the sign-in page's address for a browser that did not open", async () => {
  const writeText = vi.fn(async () => {});
  vi.stubGlobal("navigator", { ...navigator, clipboard: { writeText } });
  const core = coreOf({
    login: async () =>
      read({ session: session({ url: URL, takesCode: true }) }),
  });
  render(<ClaudeLogin core={core} always />);

  fireEvent.click(await screen.findByRole("button", { name: "Copy address" }));

  expect(writeText).toHaveBeenCalledWith(URL);
  expect(
    await screen.findByRole("button", { name: "Address copied" }),
  ).toBeTruthy();
  vi.unstubAllGlobals();
});

const EXPIRED = "The sign-in expired: no code came within 10 minutes.";

test("says a sign-in expired where it was seen running", async () => {
  const answers = [
    read({ session: session({ state: "starting" }) }),
    read({ session: session({ state: "expired" }) }),
  ];
  const core = coreOf({
    login: async () => (answers.length > 1 ? answers.shift()! : answers[0]),
  });
  render(<ClaudeLogin core={core} always />);

  expect(
    await screen.findByText(EXPIRED, undefined, { timeout: 4000 }),
  ).toBeTruthy();
});

test("a screen opened after a sign-in expired does not say it", async () => {
  const core = coreOf({
    login: async () => read({ session: session({ state: "expired" }) }),
  });
  render(<ClaudeLogin core={core} always />);

  expect(await screen.findByText("Not signed in.")).toBeTruthy();
  expect(screen.queryByText(EXPIRED)).toBeNull();
});

test("fetches Claude Code where the person's Mac lacks it, then offers the sign-in", async () => {
  let installed = false;
  const core = coreOf({
    ...macLacking(() => installed),
    fetchEngine: async () => {
      installed = true;
    },
    login: async () => (installed ? missing : read({ state: "notInstalled" })),
  });
  render(<ClaudeLogin core={core} always />);

  fireEvent.click(await screen.findByRole("button", { name: "Download" }));

  await screen.findByRole(
    "button",
    { name: "Sign in to Claude" },
    { timeout: 3000 },
  );
  expect(screen.queryByText(/install\.sh/)).toBeNull();
});

function macLacking(installed: () => boolean): Partial<Core> {
  return {
    engines: async () =>
      catalog.slice(0, 1).map((each) => ({
        ...each,
        fetched: true,
        installed: installed(),
      })),
    engineFetches: async () => [
      {
        harness: "claude-code",
        installed: installed(),
        size: 200_000_000,
        fetching: false,
        done: 0,
        failure: "",
        maker: "Anthropic",
        license: "Their terms",
        terms: "https://example.com/terms",
      },
    ],
  };
}

import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { ClaudeLogin } from "./ClaudeLogin";
import { LanguageProvider } from "./i18n";
import {
  type Core,
  type Login,
  type LoginAnswer,
  type LoginSession,
  LoginState,
} from "./place";
import { stubAccount } from "./stubAccount";
import { stubHub } from "./stubHub";
import { stubOrganization } from "./stubOrganization";
import { stubRegisteredBots } from "./stubRegisteredBots";
import { stubLogin } from "./stubLogin";
import { stubSettings } from "./stubSettings";

afterEach(() => {
  cleanup();
  localStorage.clear();
});

const URL = "https://claude.example/oauth/authorize?state=1";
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
  render(<ClaudeLogin core={core} waiting={false} />);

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

test("shows what the daemon answers of a code it refused", async () => {
  const core = coreOf({
    login: async () =>
      read({ session: session({ url: URL, takesCode: true }) }),
    answerLogin: async () =>
      read({
        session: session({
          state: "failed",
          message: "the harness refused the code",
        }),
      }),
  });
  render(<ClaudeLogin core={core} waiting={false} />);

  fireEvent.change(await screen.findByLabelText("Code from Claude"), {
    target: { value: "wrong" },
  });
  fireEvent.click(screen.getByRole("button", { name: "Sign in" }));

  expect(
    await screen.findByText(
      "The sign-in failed. Start again. the harness refused the code",
    ),
  ).toBeTruthy();
  expect(
    screen.getByRole("button", { name: "Sign in to Claude" }),
  ).toBeTruthy();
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
  render(<ClaudeLogin core={core} waiting={false} />);

  fireEvent.click(await screen.findByRole("button", { name: "Cancel" }));

  expect(await screen.findByText("The sign-in was cancelled.")).toBeTruthy();
  expect(cancelLogin).toHaveBeenCalled();
});

test("tells the person to finish in the browser when the session takes no code", async () => {
  const core = coreOf({
    login: async () => read({ session: session({ url: URL }) }),
  });
  render(<ClaudeLogin core={core} waiting={false} />);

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
      <ClaudeLogin core={core} waiting={false} />
    </LanguageProvider>,
  );

  expect(
    await screen.findByText("브라우저에서 로그인을 마치세요"),
  ).toBeTruthy();
  expect(screen.queryByLabelText("Claude에서 받은 코드")).toBeNull();
});

test("shows nothing where the bots are signed in and none waits", async () => {
  const login = vi.fn(stubLogin.login);
  render(<ClaudeLogin core={coreOf({ login })} waiting={false} />);

  await waitFor(() => expect(login).toHaveBeenCalled());
  expect(screen.queryByRole("region")).toBeNull();
});

test.each([
  [LoginState.LoginDaemonOlder, "too old to sign bots in"],
  [LoginState.LoginNone, "started without a login folder"],
] as const)(
  "says why a waiting bot cannot be signed in where the daemon answers %s",
  async (state, why) => {
    const core = coreOf({ login: async () => ({ state, detail: "x" }) });
    render(<ClaudeLogin core={core} waiting />);

    expect(await screen.findByText(new RegExp(why))).toBeTruthy();
    expect(screen.queryByRole("alert")).toBeNull();
    expect(screen.queryByRole("button")).toBeNull();
  },
);

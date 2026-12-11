import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { ClaudeLogin } from "./ClaudeLogin";
import type { Core, LoginAnswer } from "./place";
import { stubAccount } from "./stubAccount";
import { stubHub } from "./stubHub";
import { stubLogin } from "./stubLogin";

afterEach(cleanup);

const URL = "https://claude.example/oauth/authorize?state=1";
const AT = "2026-12-11T09:00:00Z";

const missing: LoginAnswer = { state: "read", login: { state: "missing" } };

const coreOf = (login: Partial<Core>): Core =>
  ({
    ...stubAccount,
    ...stubHub,
    ...stubLogin,
    openLink: vi.fn(),
    ...login,
  }) as Core;

test("signs the bots in with the code the person pastes, and forgets it", async () => {
  const answerLogin = vi.fn(async (): Promise<LoginAnswer> => ({
    state: "read",
    login: {
      state: "loggedIn",
      account: "sam@example.com",
      session: { id: "s1", state: "succeeded" },
    },
  }));
  const core = coreOf({
    login: async () => missing,
    startLogin: async () => ({
      state: "read",
      login: {
        state: "missing",
        session: { id: "s1", state: "waitingForCode", url: URL, expiresAt: AT },
      },
    }),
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
    login: async () => ({
      state: "read",
      login: {
        state: "missing",
        session: { id: "s1", state: "waitingForCode", url: URL },
      },
    }),
    answerLogin: async () => ({
      state: "read",
      login: {
        state: "missing",
        session: {
          id: "s1",
          state: "failed",
          message: "the harness refused the code",
        },
      },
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
  const cancelLogin = vi.fn(async (): Promise<LoginAnswer> => ({
    state: "read",
    login: { state: "missing", session: { id: "s1", state: "cancelled" } },
  }));
  const core = coreOf({
    login: async () => ({
      state: "read",
      login: {
        state: "missing",
        session: { id: "s1", state: "waitingForCode", url: URL },
      },
    }),
    cancelLogin,
  });
  render(<ClaudeLogin core={core} waiting={false} />);

  fireEvent.click(await screen.findByRole("button", { name: "Cancel" }));

  expect(await screen.findByText("The sign-in was cancelled.")).toBeTruthy();
  expect(cancelLogin).toHaveBeenCalled();
});

test("shows nothing where the bots are signed in and none waits", async () => {
  const login = vi.fn(stubLogin.login);
  render(<ClaudeLogin core={coreOf({ login })} waiting={false} />);

  await waitFor(() => expect(login).toHaveBeenCalled());
  expect(screen.queryByRole("region")).toBeNull();
});

test.each([
  ["daemonOlder", "too old to sign bots in"],
  ["none", "started without a login folder"],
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

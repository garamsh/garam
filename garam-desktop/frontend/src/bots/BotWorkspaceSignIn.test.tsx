import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { stubLocalStorage } from "@garam/design/testing/storage";

import { BotWorkspaceSignIn } from "./BotWorkspaceSignIn";
import type { Participant } from "../core/hub";
import { LanguageProvider } from "../i18n";
import { chooseRole } from "../testing/chooseRole";
import { NewBotCard } from "./NewBotCard";
import {
  type Core,
  type LoginAnswer,
  type LoginSession,
  LoginState,
} from "../core/place";
import { stubCore } from "../testing/stubCore";
import { WorkspaceKind } from "./workspaceKind";

// Stands for the second kind of workspace a microVM brings back (#3007).
const MICROVM = "microvm" as WorkspaceKind;

stubLocalStorage();

afterEach(() => {
  cleanup();
  localStorage.clear();
  vi.useRealTimers();
});

const URL = "https://claude.example/oauth/authorize?state=1";
const AT = "2026-12-11T09:00:00Z";
const bot = { id: "scout", name: "Scout" } as Participant;

const sessionOf = (over: Partial<LoginSession>): LoginSession => ({
  id: "s1",
  state: "waitingForCode",
  bot: "scout",
  url: URL,
  createdAt: AT,
  updatedAt: AT,
  ...over,
});
const read = (session: LoginSession): LoginAnswer => ({
  state: LoginState.LoginRead,
  detail: "",
  login: { harness: "claude-code", state: "missing", session },
});

const inLanguage = (language: string, node: React.ReactNode) => (
  <LanguageProvider
    core={
      {
        language: vi.fn(async () => language),
        setLanguage: vi.fn(async (kept: string) => kept),
      } as never
    }
  >
    {node}
  </LanguageProvider>
);

test("shows the address, takes the code, forgets it, and shows the result", async () => {
  const openLink = vi.fn();
  const startBotLogin = vi.fn(async () => read(sessionOf({})));
  const answerLogin = vi.fn(async () =>
    read(sessionOf({ state: "succeeded" })),
  );
  const done = vi.fn();
  const core = stubCore({ openLink, startBotLogin, answerLogin });
  render(<BotWorkspaceSignIn core={core} bot={bot} done={done} />);

  fireEvent.click(
    await screen.findByRole("button", { name: "Sign in to Claude" }),
  );
  const field = (await screen.findByLabelText(
    "Code from Claude",
  )) as HTMLInputElement;
  expect(startBotLogin).toHaveBeenCalledWith("scout");
  expect(openLink).toHaveBeenCalledWith(URL);

  fireEvent.change(field, { target: { value: " abc#123 " } });
  fireEvent.click(screen.getByRole("button", { name: "Sign in" }));

  expect(
    await screen.findByText("Scout is signed in to Claude."),
  ).toBeDefined();
  expect(answerLogin).toHaveBeenCalledWith("s1", "abc#123");
  fireEvent.click(screen.getByRole("button", { name: "Done" }));
  expect(done).toHaveBeenCalledTimes(1);
});

test("says in its own words that Claude did not finish in time", async () => {
  const core = stubCore({
    startBotLogin: async () =>
      read(
        sessionOf({
          state: "failed",
          reason: "timedOut",
          message: "the engine's sign-in was not finished in time",
        }),
      ),
  });
  render(<BotWorkspaceSignIn core={core} bot={bot} done={vi.fn()} />);
  fireEvent.click(
    await screen.findByRole("button", { name: "Sign in to Claude" }),
  );

  expect(
    await screen.findByText(
      "The sign-in didn’t finish in time. Sign in again.",
    ),
  ).toBeDefined();
  expect(document.body.textContent).not.toContain("the engine");
  expect(
    screen.getByRole("button", { name: "Sign in to Claude" }),
  ).toBeDefined();
});

test("follows its own bot's session by the login's list while another bot signs in beside it", async () => {
  const mine = sessionOf({ id: "mine" });
  const other = sessionOf({
    id: "other",
    bot: "ivy",
    url: "https://claude.example/other",
  });
  const both = (shown: LoginSession): LoginAnswer => ({
    state: LoginState.LoginRead,
    detail: "",
    // `session` shows the other bot's: it is the one login's one session of several (LOGIN-12).
    login: {
      harness: "claude-code",
      state: "missing",
      session: shown,
      botSessions: [other, mine],
    },
  });
  const openLink = vi.fn();
  const answerLogin = vi.fn(async () => both(other));
  const core = stubCore({
    startBotLogin: async () => both(other),
    answerLogin,
    openLink,
  });
  render(<BotWorkspaceSignIn core={core} bot={bot} done={() => {}} />);

  fireEvent.click(
    await screen.findByRole("button", { name: "Sign in to Claude" }),
  );
  const field = await screen.findByLabelText("Code from Claude");
  fireEvent.change(field, { target: { value: "abc#123" } });
  fireEvent.click(screen.getByRole("button", { name: "Sign in" }));

  await waitFor(() =>
    expect(answerLogin).toHaveBeenCalledWith("mine", "abc#123"),
  );
});

test("cancels only its own bot's sign-in", async () => {
  const cancelBotLogin = vi.fn(async () =>
    read(sessionOf({ state: "cancelled" })),
  );
  const core = stubCore({
    startBotLogin: async () => read(sessionOf({})),
    cancelBotLogin,
  });
  render(<BotWorkspaceSignIn core={core} bot={bot} done={() => {}} />);

  fireEvent.click(
    await screen.findByRole("button", { name: "Sign in to Claude" }),
  );
  fireEvent.click(await screen.findByRole("button", { name: "Cancel" }));

  await waitFor(() => expect(cancelBotLogin).toHaveBeenCalledWith("scout"));
});

test("asks again while the bot's workspace is not running yet", async () => {
  vi.useFakeTimers();
  const startBotLogin = vi
    .fn<Core["startBotLogin"]>()
    .mockResolvedValueOnce({
      state: LoginState.LoginNotReady,
      detail: "",
    })
    .mockResolvedValue(read(sessionOf({})));
  const core = stubCore({ startBotLogin, openLink: vi.fn() });
  render(<BotWorkspaceSignIn core={core} bot={bot} done={() => {}} />);

  fireEvent.click(screen.getByRole("button", { name: "Sign in to Claude" }));
  await act(async () => {
    await vi.advanceTimersByTimeAsync(10);
  });
  expect(
    screen.getByText("Waiting for Scout’s workspace to start…"),
  ).toBeDefined();
  await act(async () => {
    await vi.advanceTimersByTimeAsync(3_000);
  });

  expect(startBotLogin).toHaveBeenCalledTimes(2);
  expect(screen.getByLabelText("Code from Claude")).toBeDefined();
  expect(screen.getByRole("button", { name: "Later" })).toBeDefined();
});

test("words the step in Korean", async () => {
  const core = stubCore({
    startBotLogin: async () => read(sessionOf({})),
    openLink: vi.fn(),
  });
  render(
    inLanguage(
      "ko",
      <BotWorkspaceSignIn core={core} bot={bot} done={() => {}} />,
    ),
  );

  expect(
    await screen.findByRole("heading", { name: "Scout의 Claude 로그인" }),
  ).toBeDefined();
  expect(screen.getByRole("button", { name: "나중에" })).toBeDefined();
});

test("follows a bot made in a container with its sign-in before the card ends", async () => {
  const made = { id: "scout", name: "Scout", workspaceKind: "" } as Participant;
  const created = vi.fn();
  const core = stubCore({
    workspaceDefault: async () => MICROVM,
    createBot: vi.fn(async () => made),
    startBotLogin: async () => read(sessionOf({})),
    openLink: vi.fn(),
  });
  render(<NewBotCard core={core} created={created} openAccounts={() => {}} />);

  chooseRole();
  fireEvent.change(await screen.findByLabelText("Name"), {
    target: { value: "Scout" },
  });
  fireEvent.change(screen.getByLabelText("Instructions"), {
    target: { value: "Watches the site" },
  });
  await screen.findByText(/sign in to Claude for it/);
  fireEvent.click(screen.getByRole("button", { name: "Create bot" }));

  expect(
    await screen.findByRole("heading", { name: "Sign in to Claude for Scout" }),
  ).toBeDefined();
  expect(created).not.toHaveBeenCalled();
  fireEvent.click(screen.getByRole("button", { name: "Later" }));
  await waitFor(() => expect(created).toHaveBeenCalledWith(made));
});

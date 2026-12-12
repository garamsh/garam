import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { AiAccounts } from "./AiAccounts";
import { LanguageProvider } from "./i18n";
import { NewBotCard } from "./NewBotCard";
import {
  AccountsState,
  type EngineAccount,
  type LoginAnswer,
  LoginState,
  SignInKind,
} from "./place";
import { stubCore } from "./stubCore";
import { catalog } from "./stubSettings";

afterEach(() => {
  cleanup();
  localStorage.clear();
});

const korean = (screen: React.ReactNode) => {
  localStorage.setItem("garam-desktop:language", "ko");
  return render(
    <LanguageProvider
      core={{ language: async () => "ko", setLanguage: async () => "ko" }}
    >
      {screen}
    </LanguageProvider>,
  );
};

const expired: EngineAccount = {
  id: "c",
  label: "Old",
  kind: "subscription",
  state: "expired",
};

const waiting = async (): Promise<LoginAnswer> => ({
  state: LoginState.LoginRead,
  detail: "",
  login: {
    harness: "codex",
    state: "missing",
    session: {
      id: "s1",
      state: "waitingForCode",
      url: "https://auth.example/d",
      userCode: "ABCD-1234",
    },
  } as never,
});

test("the accounts' sign-in says its buttons and states in Korean", async () => {
  const core = stubCore({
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
    ],
    listAccounts: async (harness) =>
      harness === "claude-code" || harness === "codex"
        ? { state: AccountsState.AccountsRead, accounts: [expired], detail: "" }
        : { state: AccountsState.AccountsNone, accounts: [], detail: "" },
    startAccountLogin: waiting,
    openLink: vi.fn(),
  });
  korean(<AiAccounts core={core} />);

  await screen.findAllByText("Old");
  expect(screen.getByRole("button", { name: "계정 추가" })).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: "다시 로그인" }));

  expect(await screen.findByText("ABCD-1234")).toBeTruthy();
  expect(screen.getByText(/로그인 페이지에 이 코드를 입력하세요/)).toBeTruthy();
  expect(screen.getByRole("button", { name: "취소" })).toBeTruthy();
  expect(
    await screen.findByText(
      /앱에서 로그인하지 않습니다\. 이 PC에서 “codex login”로 로그인한 뒤/,
    ),
  ).toBeTruthy();
});

test("the first-run card tells a command engine's login in Korean", async () => {
  const codex = {
    ...catalog.find((each) => each.id === "codex")!,
    installed: true,
  };
  expect(codex.signIn.kind).toBe(SignInKind.SignInCommand);
  korean(
    <NewBotCard
      core={stubCore({ engines: async () => [codex] })}
      first
      created={vi.fn()}
    />,
  );

  await waitFor(() =>
    expect(
      screen.getByText(
        /이 PC에서 “codex login”로 로그인한 뒤 “garam-bot engine-login import codex”로 데몬에 그 로그인을 넘기세요/,
      ),
    ).toBeTruthy(),
  );
});

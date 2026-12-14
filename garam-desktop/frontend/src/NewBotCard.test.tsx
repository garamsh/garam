import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { stubLocalStorage } from "@garam/design/testing/storage";

import { LanguageProvider } from "./i18n";
import { NewBotCard } from "./NewBotCard";
import { type Core, EngineLoginOutcome, LoginState } from "./place";
import { stubCore } from "./stubCore";
import { catalog } from "./stubSettings";

stubLocalStorage();

afterEach(() => {
  cleanup();
  localStorage.clear();
});

test("words the worker model in Korean where the account speaks it", async () => {
  const core = stubCore({
    login: async () => ({
      state: LoginState.LoginRead,
      detail: "",
      login: { harness: "claude-code", state: "loggedIn", account: "a@b.c" },
    }),
  });
  const language = {
    language: vi.fn(async () => "ko"),
    setLanguage: vi.fn(async (kept: string) => kept),
  };
  render(
    <LanguageProvider core={language as never}>
      <NewBotCard core={core} created={() => {}} cancel={() => {}} />
    </LanguageProvider>,
  );

  expect(
    await screen.findByRole("heading", { level: 1, name: "새 봇" }),
  ).toBeDefined();
  for (const label of [
    "이름",
    "무엇을 위한 봇인가요?",
    "더 알려 줄 내용이 있나요? (선택)",
  ]) {
    expect(screen.getByLabelText(label)).toBeDefined();
  }
  expect(screen.getByRole("button", { name: "봇 만들기" })).toBeDefined();
  expect(screen.getByRole("button", { name: "취소" })).toBeDefined();

  fireEvent.click(screen.getByRole("button", { name: "추가 설정" }));

  expect(await screen.findByRole("combobox", { name: "모델" })).toBeDefined();
  expect(
    screen.getByRole("option", { name: "Claude Code 기본값" }),
  ).toBeDefined();
  expect(screen.getByLabelText("접속할 수 있는 다른 사이트")).toBeDefined();
  expect(
    screen.getByLabelText("작업 사이에도 파일과 기억을 유지합니다"),
  ).toBeDefined();
  const worker = screen.getByRole("combobox", { name: "작업에 쓸 모델" });
  expect(worker).toBeDefined();
  expect(
    screen.getByRole("option", { name: "봇의 모델과 같게 합니다" }),
  ).toBeDefined();
});

// A card on a PC whose only engine is Codex, in the language given.
function codexCard(core: Core, language = "en") {
  const languages = {
    language: vi.fn(async () => language),
    setLanguage: vi.fn(async (kept: string) => kept),
  };
  render(
    <LanguageProvider core={languages as never}>
      <NewBotCard core={core} created={() => {}} cancel={() => {}} />
    </LanguageProvider>,
  );
}

const codexOnly = async () => catalog.filter((each) => each.id === "codex");

test("gives the daemon this PC's Codex login beside the command", async () => {
  const importEngineLogin = vi.fn<Core["importEngineLogin"]>(async () => ({
    outcome: EngineLoginOutcome.EngineLoginImported,
    detail: "",
  }));
  codexCard(stubCore({ engines: codexOnly, importEngineLogin }));

  expect(
    await screen.findByText(/garam-bot engine-login import codex/),
  ).toBeDefined();
  fireEvent.click(
    screen.getByRole("button", {
      name: "Give the daemon this PC’s Codex login",
    }),
  );

  expect((await screen.findByRole("status")).textContent).toBe(
    "The daemon has this PC’s Codex login. Every bot on Codex uses it.",
  );
  expect(importEngineLogin).toHaveBeenCalledWith("codex");
  expect(
    screen.queryByRole("button", {
      name: "Give the daemon this PC’s Codex login",
    }),
  ).toBeNull();
});

test("says what kept the daemon from the login, and asks again", async () => {
  const importEngineLogin = vi
    .fn<Core["importEngineLogin"]>()
    .mockResolvedValueOnce({
      outcome: EngineLoginOutcome.EngineLoginNone,
      detail: "",
    })
    .mockResolvedValueOnce({
      outcome: EngineLoginOutcome.EngineLoginRefused,
      detail: "",
    })
    .mockResolvedValueOnce({
      outcome: EngineLoginOutcome.EngineLoginFailed,
      detail: 'garam-bot: unknown command "engine-login"',
    });
  codexCard(stubCore({ engines: codexOnly, importEngineLogin }));
  const button = await screen.findByRole("button", {
    name: "Give the daemon this PC’s Codex login",
  });

  fireEvent.click(button);
  expect((await screen.findByRole("alert")).textContent).toBe(
    "This account has no Codex login yet: sign in with “codex login” first, then try again.",
  );
  fireEvent.click(button);
  expect(
    await screen.findByText(
      "The password was not given, so the daemon did not get the login.",
    ),
  ).toBeDefined();
  fireEvent.click(button);
  expect(
    await screen.findByText(
      'The login was not given to the daemon: garam-bot: unknown command "engine-login"',
    ),
  ).toBeDefined();
});

test("offers the import in Korean, and not for an engine the daemon imports no login of", async () => {
  codexCard(stubCore({ engines: codexOnly }), "ko");
  expect(
    await screen.findByRole("button", {
      name: "이 PC의 Codex 로그인을 데몬에 넘기기",
    }),
  ).toBeDefined();
  cleanup();

  codexCard(
    stubCore({
      engines: async () =>
        catalog
          .filter((each) => each.id === "pi")
          .map((each) => ({ ...each, installed: true })),
    }),
  );
  expect(
    await screen.findByText(/garam-bot engine-login import pi/),
  ).toBeDefined();
  expect(screen.queryByRole("button", { name: /login$/ })).toBeNull();
});

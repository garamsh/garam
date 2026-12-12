import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { stubLocalStorage } from "@garam/design/testing/storage";

import { LanguageProvider } from "./i18n";
import { NewBotCard } from "./NewBotCard";
import { LoginState } from "./place";
import { stubCore } from "./stubCore";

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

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
      <NewBotCard core={core} created={() => {}} />
    </LanguageProvider>,
  );

  fireEvent.click(screen.getByRole("button", { name: "More settings" }));

  const worker = await screen.findByRole("combobox", {
    name: "작업에 쓸 모델",
  });
  expect(worker).toBeDefined();
  expect(
    screen.getByRole("option", { name: "봇의 모델과 같게 합니다" }),
  ).toBeDefined();
});

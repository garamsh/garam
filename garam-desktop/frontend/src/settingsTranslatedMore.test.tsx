import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";

import { Automations } from "./Automations";
import { ClaudeLogin } from "./ClaudeLogin";
import { Connectors } from "./Connectors";
import { HubSettings } from "./HubSettings";
import { LanguageProvider } from "./i18n";
import { Secrets } from "./Secrets";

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

test("Secrets is in Korean", async () => {
  korean(
    <Secrets
      core={
        {
          participants: async () => [],
          secrets: async () => [],
        } as never
      }
    />,
  );

  expect(screen.getByRole("heading", { name: "비밀 값" })).toBeTruthy();
  expect(screen.getByRole("button", { name: "새 비밀 값" })).toBeTruthy();
  expect(await screen.findByText("아직 비밀 값이 없습니다.")).toBeTruthy();
});

test("Connectors is in Korean", async () => {
  korean(
    <Connectors
      core={
        {
          participants: async () => [],
          connectors: async () => [],
        } as never
      }
    />,
  );

  expect(screen.getByRole("heading", { name: "커넥터" })).toBeTruthy();
  expect(await screen.findByText("아직 커넥터가 없습니다.")).toBeTruthy();
  expect(
    screen.getByRole("button", { name: "고급: MCP 서버를 직접 추가" }),
  ).toBeTruthy();
});

test("Automations is in Korean, with its schedule in Korean words", async () => {
  korean(
    <Automations
      core={
        {
          participants: async () => [{ id: "b", name: "Ada", kind: "bot" }],
          automations: async () => [
            {
              id: "a",
              bot: "b",
              text: "Hi",
              on: true,
              schedule: { every: "weekly", interval: 0, at: "09:00", days: [1, 5] },
              lastFiredAt: "",
              nextAt: "",
            },
          ],
        } as never
      }
    />,
  );

  expect(screen.getByRole("heading", { name: "자동화" })).toBeTruthy();
  expect(await screen.findByText("매주 월요일 및 금요일 09:00")).toBeTruthy();
  expect(screen.getByRole("button", { name: "끄기" })).toBeTruthy();
  expect(screen.getByText("없음")).toBeTruthy();
});

test("Bot-to-bot limits is in Korean", async () => {
  korean(
    <HubSettings
      core={
        {
          settings: async () => ({
            botToBot: true,
            mailsPerHour: 5,
            wakeDepth: 2,
            wakes: 3,
          }),
        } as never
      }
    />,
  );

  expect(screen.getByRole("heading", { name: "봇 간 메시지 한도" })).toBeTruthy();
  expect(await screen.findByText("봇끼리 메시지를 주고받을 수 있음")).toBeTruthy();
  expect(screen.getByRole("button", { name: "저장" })).toBeTruthy();
});

test("the Claude login is in Korean", async () => {
  korean(
    <ClaudeLogin
      always
      waiting={false}
      core={
        {
          login: async () => ({ state: "read", login: { state: "missing" } }),
        } as never
      }
    />,
  );

  expect(await screen.findByText("로그인되어 있지 않습니다.")).toBeTruthy();
  expect(screen.getByRole("button", { name: "Claude에 로그인" })).toBeTruthy();
});

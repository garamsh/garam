import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { BotConnectors } from "./BotConnectors";
import { BotList } from "./BotList";
import { BotUsage } from "./BotUsage";
import { LanguageProvider } from "./i18n";
import { MailList } from "./MailList";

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

test("the bots' list says each state in Korean", () => {
  korean(
    <BotList
      bots={[{ name: "ada", activity: {} } as never]}
      open={vi.fn()}
      newBot={vi.fn()}
      empty={{ detail: "" }}
    >
      {null}
    </BotList>,
  );

  expect(screen.getByRole("button", { name: "새 봇" })).toBeTruthy();
  expect(screen.getByText("알 수 없음")).toBeTruthy();
});

test("the bot usage is in Korean, with the notice's date in Korean", async () => {
  korean(
    <BotUsage
      org="o"
      core={{
        botUsage: async () => ({
          period: "2026-03",
          hours: 9,
          limit: 10,
          state: "warning" as const,
          notices: [{ kind: "warning", at: "2026-03-04T12:00:00Z" }],
        }),
      }}
    />,
  );

  expect(await screen.findByText("이번 달 10시간 중 9시간")).toBeTruthy();
  expect(screen.getByText("한도에 가까워졌습니다.")).toBeTruthy();
  expect(screen.getByText(/경고 · 3월 4일/)).toBeTruthy();
});

test("a bot's connectors are in Korean", async () => {
  korean(
    <BotConnectors
      bot="ada"
      core={
        {
          connectors: async () => [{ id: "c", name: "Mail", bots: [] }],
        } as never
      }
    />,
  );

  expect(await screen.findByRole("button", { name: "Mail 부여" })).toBeTruthy();
});

test("a mail's date is in Korean", () => {
  korean(
    <MailList
      label="메일"
      names={() => "Ada"}
      mails={[
        {
          id: "m",
          sender: "b",
          recipient: "me",
          body: "hi",
          sentAt: "2026-03-04T12:00:00Z",
        } as never,
      ]}
    />,
  );

  expect(screen.getByText(/2026\. 3\. 4\./)).toBeTruthy();
});

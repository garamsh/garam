import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { BotCluster } from "./BotCluster";
import { BotConnectors } from "./BotConnectors";
import { BotConversations } from "./BotConversations";
import { BotInbox } from "./BotInbox";
import { BotInstructions } from "./BotInstructions";
import { BotLookSetting } from "./BotLookSetting";
import { BotList } from "./BotList";
import { BotUsage } from "./BotUsage";
import { LooksContext } from "./HubAvatar";
import { LanguageProvider, useFormat } from "./i18n";
import { MailList } from "./MailList";
import { stubCore } from "./stubCore";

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

test("a bot's inbox is in Korean", async () => {
  korean(
    <BotInbox
      core={{ inbox: async () => [] } as never}
      bot={{ id: "b", name: "Ada" } as never}
      names={() => "Ada"}
      back={vi.fn()}
    />,
  );

  expect(screen.getByText("Ada의 받은편지함")).toBeTruthy();
  expect(await screen.findByText("아직 메일이 없습니다.")).toBeTruthy();
  expect(screen.getByRole("button", { name: "뒤로" })).toBeTruthy();
});

test("a bot's instructions are in Korean", async () => {
  korean(
    <BotInstructions
      core={
        {
          readBot: async () => ({
            owner: "other",
            settings: { definition: { soul: "Be kind." } },
          }),
        } as never
      }
      bot={{ name: "ada" } as never}
      changed={vi.fn()}
    />,
  );

  expect(
    screen.getByText(
      "이 PC에 선언된 봇의 정체성과 일하는 방식입니다. 앱의 메모리 안내는 따로 보관합니다.",
    ),
  ).toBeTruthy();
  expect(await screen.findByRole("textbox", { name: "지침" })).toBeTruthy();
});

test("a bot's look setting is in Korean", () => {
  korean(
    <LooksContext.Provider value={new Map([["ada", "{}"]])}>
      <BotLookSetting core={{} as never} id="ada" saved={vi.fn()} />
    </LooksContext.Provider>,
  );

  fireEvent.click(screen.getByRole("button", { name: "모습 변경" }));
  expect(screen.getByRole("button", { name: "모습 저장" })).toBeTruthy();
  expect(screen.getByRole("button", { name: "취소" })).toBeTruthy();
});

test("a bot's conversations with other bots are in Korean", async () => {
  korean(
    <BotConversations
      core={{ conversations: async () => [] } as never}
      bot={{ id: "b", name: "Ada" } as never}
      bots={new Set(["b"])}
      names={() => "Ada"}
      back={vi.fn()}
    />,
  );

  expect(screen.getByText("Ada와(과) 다른 봇의 대화")).toBeTruthy();
  expect(
    await screen.findByText("Ada은(는) 아직 다른 봇과 대화하지 않았습니다."),
  ).toBeTruthy();
});

test("times are on 24 hours in Korean and in English", () => {
  const at = new Date(2026, 2, 4, 21, 5).toISOString();
  const Time = () => (
    <time>{useFormat().time(at, { hour: "2-digit", minute: "2-digit" })}</time>
  );
  korean(<Time />);
  expect(screen.getByText("21:05")).toBeTruthy();
  cleanup();
  localStorage.setItem("garam-desktop:language", "en");
  render(
    <LanguageProvider
      core={{ language: async () => "en", setLanguage: async () => "en" }}
    >
      <Time />
    </LanguageProvider>,
  );
  expect(screen.getByText("21:05")).toBeTruthy();
});

test("a bot's place is worded in Korean", async () => {
  korean(<BotCluster core={stubCore()} bot="mira" />);

  expect(
    await screen.findByText("이 PC에 있습니다. 그대로 실행됩니다."),
  ).toBeDefined();
  expect(
    await screen.findByRole("button", { name: "기본 클러스터에 올리기" }),
  ).toBeDefined();
});

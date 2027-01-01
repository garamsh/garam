import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { BotConnectors } from "./BotConnectors";
import { BotInstructions } from "./BotInstructions";
import { BotLookSetting } from "./BotLookSetting";
import { BotList } from "./BotList";
import { BotUsage } from "./BotUsage";
import { stubCore } from "../testing/stubCore";
import { LooksContext } from "../components/HubAvatar";
import { LanguageProvider, useFormat } from "../i18n";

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
      core={stubCore()}
      bots={[{ name: "ada", activity: {} } as never]}
      open={vi.fn()}
      newBot={vi.fn()}
      changed={vi.fn()}
      paused={vi.fn()}
      chat={vi.fn()}
    />,
  );

  expect(screen.getAllByText("알 수 없음")).not.toHaveLength(0);
  for (const header of ["이름", "하는 일", "AI", "실행 위치"])
    expect(screen.getByRole("columnheader", { name: header })).toBeTruthy();
  expect(screen.getByText("이 PC")).toBeTruthy();
});

test("the bot stops are in Korean, with the notice's date in Korean", async () => {
  korean(
    <BotUsage
      org="o"
      core={{
        botUsage: async () => ({
          period: "2026-03",
          notices: [
            { kind: "disk-full", at: "2026-03-04T12:00:00Z", bot: "rev" },
          ],
        }),
      }}
    />,
  );

  expect(await screen.findByText("봇 멈춤")).toBeTruthy();
  expect(
    screen.getByText(/rev 작업 공간 중지됨: 디스크를 가득 채움, 3월 4일/),
  ).toBeTruthy();
});

test("a bot's connectors are in Korean", async () => {
  korean(
    <BotConnectors
      bot="ada"
      core={
        {
          connectors: async () => [{ id: "c", name: "Mail", bots: [] }],
          daemonStatus: async () => ({ state: "" }),
        } as never
      }
    />,
  );

  expect(await screen.findByRole("button", { name: "추가" })).toBeTruthy();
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
  for (const group of ["캐릭터", "색", "머리", "얼굴", "도구"])
    expect(screen.getByRole("group", { name: group })).toBeTruthy();
  for (const name of ["Loa", "검토", "안내", "남색", "안전모", "안경", "렌치"])
    expect(screen.getByRole("radio", { name })).toBeTruthy();
  expect(screen.getAllByRole("radio", { name: "없음" })).toHaveLength(3);
});

test("times are told as the words' language tells them", () => {
  const at = new Date(2026, 2, 4, 21, 5).toISOString();
  const Time = () => (
    <time>{useFormat().time(at, { hour: "2-digit", minute: "2-digit" })}</time>
  );
  korean(<Time />);
  expect(screen.getByText("오후 09:05")).toBeTruthy();
  cleanup();
  localStorage.setItem("garam-desktop:language", "en");
  render(
    <LanguageProvider
      core={{ language: async () => "en", setLanguage: async () => "en" }}
    >
      <Time />
    </LanguageProvider>,
  );
  expect(screen.getByText("09:05 PM")).toBeTruthy();
});

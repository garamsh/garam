import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { ChatList } from "./ChatList";
import { LanguageProvider } from "./i18n";
import { PauseDialog } from "./PauseDialog";
import { RestartDialog } from "./RestartDialog";
import { Transcript } from "./Transcript";
import { Waiting } from "./Waiting";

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

const bot = {
  name: "Ada",
  activity: {},
} as never;

test("the chat list is in Korean", () => {
  korean(
    <ChatList
      bots={[{ id: "b", name: "Ada" } as never]}
      topics={new Map()}
      working={new Set(["b"])}
      where={new Map()}
      choose={vi.fn()}
      create={vi.fn()}
    />,
  );

  expect(screen.getByRole("navigation", { name: "채팅 목록" })).toBeTruthy();
  expect(screen.getByRole("button", { name: "새로 만들기" })).toBeTruthy();
  expect(screen.getByRole("img", { name: "작업 중" })).toBeTruthy();
});

test("the pause and restart dialogs are in Korean", () => {
  korean(
    <PauseDialog
      bot={bot}
      now={0}
      stop={vi.fn()}
      close={vi.fn()}
      paused={vi.fn()}
    />,
  );
  expect(screen.getByText("Ada을(를) 일시 중지할까요?")).toBeTruthy();
  expect(screen.getByRole("button", { name: "취소" })).toBeTruthy();
  expect(screen.getByText("이 작업 후")).toBeTruthy();
  cleanup();

  korean(<RestartDialog bot={bot} now={0} restart={vi.fn()} close={vi.fn()} />);
  expect(screen.getByText("멈춘 뒤 몇 초 후에 다시 시작합니다.")).toBeTruthy();
});

test("a transcript's failure is in Korean", () => {
  korean(
    <Transcript
      entries={[
        {
          id: "1",
          sender: "me",
          recipient: "b",
          body: "hi",
          task: "failed",
        } as never,
      ]}
      left="b"
      names={(id) => (id === "b" ? "Ada" : "나")}
    />,
  );
  expect(screen.getByRole("list", { name: "대화" })).toBeTruthy();
  expect(
    screen.getByText("Ada이(가) 이 메시지에 답하지 못했습니다."),
  ).toBeTruthy();
});

test("what waits for the owner is in Korean", async () => {
  korean(
    <Waiting
      core={
        {
          grantRequests: async () => [
            { id: "r", principal: "b", action: "tool.call", resource: "c" },
          ],
          connectors: async () => [{ id: "c", name: "Mail" }],
        } as never
      }
      names={() => "Ada"}
    />,
  );
  expect(await screen.findByText("확인을 기다리는 항목")).toBeTruthy();
  expect(
    screen.getByText("Ada이(가) Mail 커넥터의 사용을 요청합니다"),
  ).toBeTruthy();
  expect(screen.getByRole("button", { name: "허용" })).toBeTruthy();
});

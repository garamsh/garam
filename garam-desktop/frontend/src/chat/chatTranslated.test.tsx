import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { ChatList } from "./ChatList";
import { NewChat } from "./NewChat";
import { LanguageProvider, translate } from "../i18n";
import { message } from "../lib/message";
import { answeredInTime, TASK_WAIT } from "../core/tasks";
import { PauseDialog } from "../bots/PauseDialog";
import { RestartDialog } from "../bots/RestartDialog";
import { Transcript } from "./Transcript";
import { GrantAsk } from "../inbox/GrantAsk";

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
      chats={[{ id: "b", name: "Ada" } as never]}
      archived={[]}
      manage={{
        rename: async () => {},
        archive: async () => undefined,
        remove: async () => ({ left: [] }),
      }}
      everyone={[]}
      unread={new Map([["b", 3]])}
      choose={vi.fn()}
      reading={false}
      rows={new Map()}
    />,
  );

  expect(screen.getByRole("navigation", { name: "채팅 목록" })).toBeTruthy();
  expect(screen.getByText("읽지 않은 메시지 3개")).toBeTruthy();
  cleanup();

  korean(
    <NewChat
      everyone={[]}
      where={new Map()}
      close={vi.fn()}
      choose={vi.fn()}
    />,
  );

  expect(screen.getByRole("dialog", { name: "새 채팅" })).toBeTruthy();
  expect(screen.getByPlaceholderText("봇 이름")).toBeTruthy();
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

test("a spent balance is said for why a message failed", () => {
  korean(
    <Transcript
      entries={[
        {
          id: "1",
          sender: "me",
          recipient: "b",
          body: "hi",
          task: "failed",
          reason: "balanceEmpty",
        } as never,
      ]}
      left="b"
      names={(id) => (id === "b" ? "Ada" : "나")}
    />,
  );
  expect(
    screen.getByText("이 키의 잔액이 부족합니다. 충전한 뒤 다시 보내 주세요."),
  ).toBeTruthy();
  expect(screen.queryByText(/답하지 못했습니다/)).toBeNull();
});

test.each([
  ["balanceEmpty", /API 크레딧이 부족해 답하지 못했습니다/],
  ["credentialRefused", /쓰는 키가 거절되어 답하지 못했습니다/],
  ["usageLimit", /사용 한도에 닿아 답하지 못했습니다/],
])(
  "an organization's bot's answer says %s in the reader's language",
  (reason, said) => {
    const answer = (id: string, body: string, alone: boolean) =>
      ({
        id,
        sender: "b",
        recipient: "me",
        body,
        failure: { reason, alone },
      }) as never;
    korean(
      <Transcript
        entries={[
          answer("1", "I could not do this.", true),
          answer("2", "I looked at the report.", false),
        ]}
        left="b"
        names={(id) => (id === "b" ? "Ada" : "나")}
      />,
    );
    expect(screen.getAllByText(said)).toHaveLength(2);
    expect(screen.queryByText("I could not do this.")).toBeNull();
    expect(screen.getByText("I looked at the report.")).toBeTruthy();
  },
);

test("a reason this app does not know is said with the bot's own sentence", () => {
  korean(
    <Transcript
      entries={[
        {
          id: "1",
          sender: "b",
          recipient: "me",
          body: "I could not do this.",
          failure: { reason: "laterReason", alone: true },
        } as never,
      ]}
      left="b"
      names={(id) => (id === "b" ? "Ada" : "나")}
    />,
  );
  expect(screen.getByText("I could not do this.")).toBeTruthy();
});

test("a key whose limit of the day is used up is said for why a message failed", () => {
  korean(
    <Transcript
      entries={[
        {
          id: "1",
          sender: "me",
          recipient: "b",
          body: "hi",
          task: "failed",
          reason: "keyLimit",
        } as never,
      ]}
      left="b"
      names={(id) => (id === "b" ? "Ada" : "나")}
    />,
  );
  expect(
    screen.getByText("이 봇이 쓰는 키의 하루 한도를 다 써서 답하지 못했습니다"),
  ).toBeTruthy();
  expect(screen.queryByText(/이 메시지에 답하지/)).toBeNull();
});

test("words from another device that did not begin are not sent again", () => {
  const { container } = korean(
    <Transcript
      entries={[
        {
          id: "1",
          sender: "me",
          recipient: "b",
          body: "hi",
          task: "failed",
          reason: "notBegun",
        } as never,
        {
          id: "2",
          sender: "me",
          recipient: "b",
          body: "hi",
          task: "failed",
          reason: "noSandbox",
        } as never,
        {
          id: "3",
          sender: "me",
          recipient: "b",
          body: "hi",
          task: "failed",
          reason: "keyLimit",
        } as never,
      ]}
      left="b"
      again={vi.fn()}
      names={(id) => (id === "b" ? "Ada" : "나")}
    />,
  );
  expect(container.textContent).toContain("시작하지 않음");
  expect(container.textContent).toContain("격리 없이 실행되어 멈췄습니다");
  // The third message alone, which failed for another reason.
  expect(screen.getAllByRole("button", { name: /다시 보내기/ })).toHaveLength(
    1,
  );
});

test("a request for a grant is in Korean", () => {
  korean(
    <GrantAsk
      core={{} as never}
      request={{ id: "r", principal: "b", action: "tool.call" } as never}
      title="Ada이(가) Mail 커넥터의 사용을 요청합니다"
      done={vi.fn()}
    />,
  );
  expect(
    screen.getByText("Ada이(가) Mail 커넥터의 사용을 요청합니다"),
  ).toBeTruthy();
  expect(screen.getByRole("button", { name: "허용" })).toBeTruthy();
  expect(screen.getByRole("button", { name: "거부" })).toBeTruthy();
});

test("a call the core never answers is said in Korean", async () => {
  vi.useFakeTimers();
  const said = answeredInTime(new Promise<never>(() => {})).catch(
    (error: unknown) =>
      message(error, (word, values) => translate("ko", word, values)),
  );

  await vi.advanceTimersByTimeAsync(TASK_WAIT);

  expect(await said).toBe("제때 답이 없습니다");
  vi.useRealTimers();
});

const fired = {
  id: "1",
  sender: "me",
  recipient: "b",
  body: "read it",
  outside: "<img src=x>\n[x](http://example.com)",
};

test("a request from outside is drawn as the words it is", () => {
  const { container } = korean(
    <Transcript
      entries={[{ ...fired, task: "done" } as never]}
      left="b"
      names={(id) => id}
    />,
  );
  fireEvent.click(screen.getByRole("button", { name: "외부 요청" }));

  expect(screen.getByText(/<img src=x>/).textContent).toBe(fired.outside);
  expect(container.querySelector("img[src=x]")).toBeNull();
  expect(screen.queryByRole("link")).toBeNull();
});

test.each([
  ["botInOrganization", "조직에 있는 봇은 쓸 수 없습니다"],
  ["waitedTooLong", "하루 동안 끝내지 못해 멈췄습니다"],
  ["noModelKey", "이 봇이 쓸 API 키가 없습니다"],
])("a failed request from outside says why: %s", (reason, words) => {
  korean(
    <Transcript
      entries={[{ ...fired, task: "failed", reason } as never]}
      left="b"
      names={(id) => id}
      again={() => {}}
    />,
  );

  expect(screen.getByText(words)).toBeTruthy();
  expect(screen.queryByRole("button", { name: "다시 보내기" })).toBeNull();
});

test.each([
  [true, 1],
  [false, 0],
])("a request that was cut says so under it: %s", (outsideCut, lines) => {
  korean(
    <Transcript
      entries={[{ ...fired, task: "done", outsideCut } as never]}
      left="b"
      names={(id) => id}
    />,
  );
  fireEvent.click(screen.getByRole("button", { name: "외부 요청" }));

  expect(
    screen.queryAllByText("요청이 길어 앞부분만 봇에게 전했습니다."),
  ).toHaveLength(lines);
});

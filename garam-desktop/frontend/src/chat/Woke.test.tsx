import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";

import { LanguageProvider } from "../i18n";
import { Transcript } from "./Transcript";

afterEach(() => {
  cleanup();
  localStorage.clear();
});

const line = "[From garam, not the owner] 2 new messages: Ada.";

const wake = (woke: object) =>
  ({
    id: "w",
    sender: "owner",
    recipient: "b",
    body: line,
    repliedTo: "",
    sentAt: new Date().toISOString(),
    task: "failed",
    woke,
  }) as never;

const korean = (woke: object) => {
  localStorage.setItem("garam-desktop:language", "ko");
  return render(
    <LanguageProvider
      core={{ language: async () => "ko", setLanguage: async () => "ko" }}
    >
      <Transcript
        entries={[wake(woke)]}
        left="b"
        names={(id) => id}
        again={() => {}}
        reply={() => {}}
      />
    </LanguageProvider>,
  );
};

test("a wake is the app's own line, not the owner's words", () => {
  korean({ messages: 2, tasks: 0, names: ["Ada"] });

  expect(screen.getByText("Ada의 메시지 2개를 보고 시작했습니다")).toBeTruthy();
  expect(screen.queryByText(line, { exact: false })).toBeNull();
  // Nothing of the line can be copied, quoted or sent again as the
  // owner's.
  expect(screen.queryByRole("button")).toBeNull();
});

test("a wake counts task changes with messages", () => {
  korean({ messages: 1, tasks: 3, names: ["Ada", "Nova"] });

  expect(
    screen.getByText(
      "Ada, Nova의 메시지 1개와 태스크 변화 3개를 보고 시작했습니다",
    ),
  ).toBeTruthy();
});

test("a wake whose sender has no name to show names nobody", () => {
  korean({ messages: 0, tasks: 1, names: [] });

  expect(screen.getByText("태스크 변화 1개를 보고 시작했습니다")).toBeTruthy();
});

test("a meeting's wake says which meeting started", () => {
  korean({ messages: 0, tasks: 0, names: null, meeting: "Standup" });

  expect(screen.getByText("Standup 회의가 시작해 시작했습니다")).toBeTruthy();
});

test("a wake by the bot's own wait says its wait ended", () => {
  korean({ messages: 0, tasks: 0, waits: 1, names: null });

  expect(screen.getByText("기다림이 끝나 시작했습니다")).toBeTruthy();
});

test("a switch of isolation says which waits it ended", () => {
  korean({
    messages: 0,
    tasks: 0,
    names: null,
    switched: [{ for: "PR 7", at: "2026-12-14T01:00:00Z" }, { for: "PR 8" }],
  });

  expect(
    screen.getByText("격리가 바뀌어 깨우지 않고 끝난 기다림: PR 7, PR 8"),
  ).toBeTruthy();
});

test("what an automation sent is one line, not the owner's words", () => {
  localStorage.setItem("garam-desktop:language", "ko");
  const entry = {
    id: "a",
    sender: "owner",
    recipient: "b",
    body: "compare the screens\nand report",
    repliedTo: "",
    sentAt: new Date().toISOString(),
    task: "done",
    byAutomation: true,
  } as never;
  render(
    <LanguageProvider
      core={{ language: async () => "ko", setLanguage: async () => "ko" }}
    >
      <Transcript
        entries={[entry]}
        left="b"
        names={(id) => id}
        again={() => {}}
        reply={() => {}}
      />
    </LanguageProvider>,
  );

  expect(
    screen.getByText("자동화로 시작했습니다: compare the screens"),
  ).toBeTruthy();
  expect(screen.queryByText("and report", { exact: false })).toBeNull();
});

test("a message a stopped bot holds says it starts nothing", () => {
  korean({ messages: 1, tasks: 0, names: ["Ada"], stopped: true });

  expect(
    screen.getByText("멈춰 있어 시작하지 않습니다: Ada의 메시지 1개"),
  ).toBeTruthy();
});

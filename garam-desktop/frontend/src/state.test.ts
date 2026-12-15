import { expect, test } from "vitest";

import { type Bot } from "./place";
import { translate } from "./i18n";
import { clock, stateOf } from "./state";

const english = (
  word: Parameters<typeof translate>[1],
  values?: Record<string, string | number>,
) => translate("en", word, values);
const inEnglish = (time: string) =>
  clock(time, (when, options) =>
    new Date(when).toLocaleTimeString("en-GB", options),
  );

const available = (reason: string, message?: string) =>
  ({
    stopped: false,
    activity: {},
    available: {
      status: "False",
      reason,
      since: "2030-01-01T10:00:00Z",
      message,
    },
  }) as unknown as Bot;

test("a Bot whose accounts are exhausted shows the daemon's message", () => {
  expect(
    stateOf(
      available("AuthExhausted", "auth exhausted, resumes 15:04"),
      english,
      inEnglish,
    ).sentence,
  ).toBe("auth exhausted, resumes 15:04");
});

test("a Bot with exhausted accounts and no message shows a fixed sentence", () => {
  expect(stateOf(available("AuthExhausted"), english, inEnglish).sentence).toBe(
    "No AI account is ready",
  );
});

const korean = (
  word: Parameters<typeof translate>[1],
  values?: Record<string, string | number>,
) => translate("ko", word, values);
const at = (time: string) =>
  clock(time, (when, options) =>
    new Date(when).toLocaleTimeString("ko", { hourCycle: "h23", ...options }),
  );

test("the sentences of a state are Korean and name the time on 24 hours", () => {
  const { sentence } = stateOf(available("Stopped"), korean, at);
  expect(sentence).toMatch(/^\d\d:\d\d부터$/);
  expect(stateOf(available("NoWorkspace"), korean, at).sentence).toBe(
    "작업 공간이 없습니다",
  );
});

test("a Bot stopped for a full disk says so", () => {
  expect(stateOf(available("DiskFull"), english, inEnglish).sentence).toBe(
    "Its workspace was stopped because it filled the disk its plan gives it",
  );
  expect(stateOf(available("DiskFull"), korean, at).sentence).toBe(
    "요금제가 주는 디스크를 가득 채워 작업 공간이 중지되었습니다",
  );
});

test("a Bot whose start was refused for a disk still full says so", () => {
  const refused = available(
    "DiskFull",
    "The bot's machine was stopped: its data volume, the disk the organization's plan gives it, is full. It stays stopped until someone answerable for the bot starts it. The start asked for it was refused: its data volume is still full, so the machine was stopped again.",
  );
  expect(stateOf(refused, english, inEnglish).sentence).toBe(
    "Its disk is still full, so the start was refused and its workspace stopped again",
  );
  expect(stateOf(refused, korean, at).sentence).toBe(
    "디스크가 아직 가득 차 있어 다시 시작이 거절되었고 작업 공간이 다시 중지되었습니다",
  );
  // Control: a stop no start was asked of says the stop alone.
  expect(
    stateOf(
      available("DiskFull", "The bot's machine was stopped."),
      english,
      inEnglish,
    ).sentence,
  ).toBe(
    "Its workspace was stopped because it filled the disk its plan gives it",
  );
});

test("a time after noon reads on 24 hours in Korean", () => {
  const evening = new Date(2030, 0, 1, 15, 4).toISOString();
  expect(at(evening)).toBe("15:04");
});

test("a queued Bot says where it waits in its cluster's queue", () => {
  const queued = available(
    "Queued",
    "Waiting for a machine: position 2 of 3 in the queue. The cluster runs at most 6 machines at once.",
  );
  expect(stateOf(queued, english, inEnglish).sentence).toBe(
    "Waiting in its cluster's queue for a machine: number 2 of 3",
  );
  expect(stateOf(queued, korean, at).sentence).toBe(
    "클러스터의 대기열에서 머신을 기다립니다: 3개 중 2번째",
  );
  expect(stateOf(available("Queued"), english, inEnglish).sentence).toBe(
    "Waiting in its cluster's queue for a machine",
  );
});

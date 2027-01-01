import { expect, test } from "vitest";

import { type Bot } from "../core/place";
import { translate } from "../i18n";
import { clock, dayLimitEnds, stateOf } from "./state";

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

test("a Bot whose accounts all wait says why in the app's words", () => {
  const says = (message: string) =>
    stateOf(
      available("AuthExhausted", message),
      english,
      inEnglish,
      (at) => `the day of ${at}`,
    ).sentence;
  expect(says("auth exhausted, resumes 2030-01-02T06:04:00Z")).toBe(
    "Usage limit reached. Goes on: the day of 2030-01-02T06:04:00Z",
  );
  expect(says("auth exhausted, reset unknown")).toBe("Usage limit reached");
  expect(says("auth expired, the account needs a new sign-in")).toBe(
    "Sign in again under AI accounts in Settings",
  );
  expect(says("auth not confirmed, the engine has not said")).toBe(
    "The AI is not answering. Checking again",
  );
  expect(says("auth exhausted, resumes soon")).toBe(
    "auth exhausted, resumes soon",
  );
});

test("a Bot whose engine is missing or too old says so in the app's words", () => {
  const says = (message: string) =>
    stateOf(available("AuthExhausted", message), english, inEnglish).sentence;
  expect(says("the engine is not installed on this PC")).toBe(
    "Claude Code isn’t installed on this PC.",
  );
  expect(
    says(
      "the engine's version on this PC takes no login from a folder of garam's, and has to be updated",
    ),
  ).toBe("Claude Code on this PC is too old. Update it to use this bot.");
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
    new Date(when).toLocaleTimeString("ko", options),
  );

test("the sentences of a state are Korean and name the time", () => {
  const { sentence } = stateOf(available("Stopped"), korean, at);
  expect(sentence).toMatch(/^오[전후] \d{1,2}:\d\d부터$/);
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

test("a time after noon reads as Korean tells it", () => {
  const evening = new Date(2030, 0, 1, 15, 4).toISOString();
  expect(at(evening)).toBe("오후 3:04");
});

test("a queued Bot says where it waits in its cluster's queue or at its limit", () => {
  const queued = available(
    "Queued",
    "Waiting for a machine: position 2 of 3 in the queue.",
  );
  expect(stateOf(queued, english, inEnglish).sentence).toBe(
    "Waiting in its cluster's queue for a machine: number 2 of 3",
  );
  expect(stateOf(queued, korean, at).sentence).toBe(
    "클러스터의 대기열에서 머신을 기다립니다: 3개 중 2번째",
  );
  expect(stateOf(available("Queued"), english, inEnglish).sentence).toBe(
    "Waiting: the cluster has reached its workspace limit",
  );
  expect(stateOf(available("Queued"), korean, at).sentence).toBe(
    "대기 중: 클러스터의 작업 공간 수 상한에 닿았습니다",
  );
});

test("a limit of a day begins anew at the next midnight by UTC", () => {
  const ends = (at: string) => dayLimitEnds(Date.parse(at));
  expect(ends("2026-12-27T23:59:59+00:00")).toBe("2026-12-28T00:00:00.000Z");
  expect(ends("2026-12-28T00:00:00+00:00")).toBe("2026-12-29T00:00:00.000Z");
  expect(ends("2026-12-28T08:30:00+09:00")).toBe("2026-12-28T00:00:00.000Z");
});

test("a Bot with no tokens of its key left for the day says so, though it works", () => {
  const spent = (over: Partial<Bot>) =>
    stateOf(
      { ...available("Starting"), keySpent: true, ...over } as Bot,
      english,
      inEnglish,
    );
  const said = {
    kind: "notReady",
    sentence: `Today’s limit is used up. Goes on: ${inEnglish(dayLimitEnds())}`,
  };
  expect(spent({})).toEqual(said);
  expect(
    spent({
      activity: { current: { summary: "Fees", startedAt: "" } },
    } as unknown as Partial<Bot>),
  ).toEqual(said);
  expect(spent({ stopped: true }).kind).toBe("paused");
  expect(spent({ keySpent: false }).kind).toBe("starting");
});

test.each([
  "auth expired, the account needs a new sign-in",
  "the account needs a sign-in",
  "the place holds no usable account of this engine",
  "the place keeps no login for the bot, and it was given no model key",
  "this bot runs unisolated and needs a sign-in of its own",
])("a Bot with no login (%s) waits for a sign-in", (message) => {
  const state = stateOf(
    available("AuthExhausted", message),
    english,
    inEnglish,
  );
  expect(state.signIn).toBe(true);
  expect(state.sentence).not.toContain(message);
});

test("a Bot that will not run confined says so in the app's words", () => {
  const why =
    "this PC holds settings of the engine from its administrator, which a confined bot cannot be kept from";
  const state = stateOf(available("AuthExhausted", why), english, inEnglish);
  expect(state.sentence).not.toBe(why);
  expect(state.signIn).toBeUndefined();
});

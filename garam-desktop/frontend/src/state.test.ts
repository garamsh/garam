import { expect, test } from "vitest";

import { type Bot } from "./place";
import { stateOf } from "./state";

const available = (reason: string, message?: string) =>
  ({
    stopped: false,
    activity: {},
    available: { status: "False", reason, since: "2030-01-01T10:00:00Z", message },
  }) as unknown as Bot;

test("a Bot whose accounts are exhausted shows the daemon's message", () => {
  expect(
    stateOf(available("AuthExhausted", "auth exhausted, resumes 15:04")).sentence,
  ).toBe("auth exhausted, resumes 15:04");
});

test("a Bot with exhausted accounts and no message shows a fixed sentence", () => {
  expect(stateOf(available("AuthExhausted")).sentence).toBe(
    "No AI account is ready",
  );
});

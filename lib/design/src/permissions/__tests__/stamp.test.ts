import { describe, expect, test } from "vitest";

import { stamp } from "../stamp";

describe("when something was done", () => {
  const now = new Date("2026-12-28T12:00:00Z");

  test.each([
    ["2026-12-28T05:20:00Z", "오늘 오후 2:20"],
    ["2026-12-21T01:02:00Z", "12월 21일 오전 10:02"],
    ["2025-12-03T00:15:00Z", "2025년 12월 3일 오전 9:15"],
    // The day is the reader's, not UTC's.
    ["2026-12-27T16:00:00Z", "오늘 오전 1:00"],
  ])("says %s as %s", (at, said) => {
    expect(stamp(at, now, "ko", "Asia/Seoul")).toBe(said);
  });
});

import { describe, expect, it } from "vitest";

import { laterTime } from "../marks";

describe("laterTime", () => {
  const at = (day: number, hour: number) => new Date(2027, 0, day, hour);

  it("is nine the next morning", () => {
    expect(laterTime("tomorrow", at(6, 23))).toBe(at(7, 9).toISOString());
  });

  it("is nine on the Monday after, from any day", () => {
    // 2027-01-04 is a Monday.
    for (const day of [4, 8, 10])
      expect(laterTime("nextWeek", at(day, 15))).toBe(at(11, 9).toISOString());
  });
});

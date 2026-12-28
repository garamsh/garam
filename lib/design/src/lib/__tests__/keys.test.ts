import { afterEach, expect, it } from "vitest";

import { ariaKeys, keys, macKeys } from "../keys";

afterEach(() => macKeys(false));

it("writes a key as it is named off a Mac", () => {
  expect(keys("Ctrl Alt H")).toBe("Ctrl Alt H");
  expect(ariaKeys("Control+Alt+H")).toBe("Control+Alt+H");
});

it("writes a key as a Mac does", () => {
  macKeys(true);
  expect(keys("Ctrl Alt H")).toBe("⌥⌘H");
  expect(keys("Alt Shift ↑")).toBe("⌥⇧↑");
  expect(keys("Ctrl Enter")).toBe("⌘↩");
  expect(keys("Alt →")).toBe("⌥→");
  expect(ariaKeys("Control+Alt+1")).toBe("Meta+Alt+1");
});

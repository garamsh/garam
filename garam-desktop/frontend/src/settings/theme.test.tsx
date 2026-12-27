import { afterEach, expect, test, vi } from "vitest";

import { followSystemTheme } from "./theme";

afterEach(() => vi.unstubAllGlobals());

test("follows the desktop's colour scheme as it changes", () => {
  let dark = true;
  let changed = () => {};
  vi.stubGlobal("matchMedia", () => ({
    get matches() {
      return dark;
    },
    addEventListener: (_: string, listener: () => void) => {
      changed = listener;
    },
  }));

  followSystemTheme();
  expect(document.documentElement.classList.contains("dark")).toBe(true);

  dark = false;
  changed();
  expect(document.documentElement.classList.contains("dark")).toBe(false);
});

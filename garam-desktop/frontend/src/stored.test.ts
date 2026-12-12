import { afterEach, expect, test } from "vitest";

import { moveStored } from "./stored";

afterEach(() => localStorage.clear());

test("moves what one owner kept to another and leaves the rest", () => {
  localStorage.setItem("garam-desktop:user:sam:stars", "[1]");
  localStorage.setItem("garam-desktop:user:sam:sidebar", "{}");
  localStorage.setItem("garam-desktop:user:samuel:stars", "[2]");
  localStorage.setItem("garam-desktop:local:stars", "[3]");

  moveStored("user:sam", "user:Sam L.");

  expect(localStorage.getItem("garam-desktop:user:Sam L.:stars")).toBe("[1]");
  expect(localStorage.getItem("garam-desktop:user:Sam L.:sidebar")).toBe("{}");
  expect(localStorage.getItem("garam-desktop:user:sam:stars")).toBeNull();
  expect(localStorage.getItem("garam-desktop:user:samuel:stars")).toBe("[2]");
  expect(localStorage.getItem("garam-desktop:local:stars")).toBe("[3]");
});

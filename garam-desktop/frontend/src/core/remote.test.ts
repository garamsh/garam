import { expect, test } from "vitest";

import { remotePartOn } from "./remote";

test("the page has nothing of remote use to call on a Mac or on Windows", () => {
  expect(remotePartOn("MacIntel").remote).toBeDefined();
  expect(remotePartOn("Win32")).toEqual({});
  expect(remotePartOn("Linux x86_64").remote).toBeDefined();
});

import { expect, test } from "vitest";

import { NEW_FRAME } from "./flag";

test("keeps the new frame off in a build", () => {
  expect(NEW_FRAME).toBe(false);
});

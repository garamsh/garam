import { expect, test } from "vitest";

import { drawnPerson } from "./drawnPerson";

test("a bot garam answers a look for is drawn with it, and one without is left to its ID", () => {
  const scout = { id: "bot/scout", name: "Scout", bot: true, you: false };

  expect(
    drawnPerson({ ...scout, look: { color: "lime", head: "hardhat" } }).look,
  ).toEqual({ color: "lime", head: "hardhat", face: null, tool: null });
  expect(drawnPerson(scout).look).toBeUndefined();
});

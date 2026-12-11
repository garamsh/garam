import { expect, test } from "vitest";

import { openedChat } from "./place";

test("reads the chat an open-chat event carries, and nothing else", () => {
  expect(openedChat({ participant: "ada", message: "m1" })).toEqual({
    participant: "ada",
    message: "m1",
  });
  for (const data of [
    undefined,
    null,
    "ada",
    { participant: "ada" },
    { participant: "ada", message: 1 },
  ])
    expect(openedChat(data)).toBeUndefined();
});

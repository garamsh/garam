import { expect, test, vi } from "vitest";

import { coworkDrafts, type WritingCalls } from "./coworkDrafts";

test("asks the core for the space, as the account the page reads it as", async () => {
  const writing = { id: "r", page: "p", version: 1, draft: { runs: [] } };
  const calls = {
    KeepWriting: vi.fn(async () => "full"),
    DropWriting: vi.fn(async () => {}),
    Writings: vi.fn(async () => [writing]),
    WritingPages: vi.fn(async () => null),
    DiscardWriting: vi.fn(async () => {}),
    WritingAccess: vi.fn(async () => true),
  };
  const store = coworkDrafts(calls as unknown as WritingCalls, "acme", "alice");

  expect(await store.keep(writing)).toBe("full");
  expect(calls.KeepWriting).toHaveBeenCalledWith("acme", "alice", writing);
  calls.KeepWriting.mockResolvedValue("");
  expect(await store.keep(writing)).toBe("off");
  expect(await store.take("p")).toEqual([writing]);
  expect(calls.Writings).toHaveBeenCalledWith("acme", "alice", "p");
  expect(await store.pages()).toEqual([]);
  await store.drop("r");
  expect(calls.DropWriting).toHaveBeenCalledWith("acme", "alice", "r");
  await store.discard("p");
  expect(calls.DiscardWriting).toHaveBeenCalledWith("acme", "alice", "p");
  expect(await store.access("p", false)).toBe(true);
  expect(calls.WritingAccess).toHaveBeenCalledWith("acme", "alice", "p", false);
});

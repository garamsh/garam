// @vitest-environment jsdom
import { cleanup, renderHook, waitFor } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { useLeftWork } from "./useLeftWork";
import type { Core } from "../core/place";
import { stubCore } from "../testing/stubCore";

afterEach(cleanup);

const worker = (id: string, chat: string, over: object = {}) =>
  ({
    id,
    chat,
    name: id,
    keptBytes: 10,
    unread: false,
    since: "2027-01-02T00:00:00Z",
    ...over,
  }) as Awaited<ReturnType<Core["keptWorkers"]>>[number];

const chat = (id: string) =>
  ({ chat: id, with: "ada" }) as Awaited<
    ReturnType<Core["conversations"]>
  >[number];

const core = (over: Partial<Core>): Core => ({
  ...stubCore(),
  keptWorkers: async () => [
    worker("here", "ada"),
    worker("gone", "ada~2"),
    worker("unread", "ada~2", { unread: true }),
  ],
  conversations: async () => [chat("ada")],
  ...over,
});

test("lists only what workers of deleted chats left", async () => {
  const of = core({});
  const { result } = renderHook(() => useLeftWork(of, "ada", true));

  await waitFor(() =>
    expect(result.current.items).toEqual([
      {
        id: "gone",
        worker: "gone",
        bytes: 10,
        since: "2027-01-02T00:00:00Z",
        removes: undefined,
        unread: false,
      },
      {
        id: "unread",
        worker: "unread",
        bytes: undefined,
        since: "2027-01-02T00:00:00Z",
        removes: undefined,
        unread: true,
      },
    ]),
  );
});

test("lists nothing where the chats cannot be read", async () => {
  const conversations = vi.fn(async () => {
    throw new Error("down");
  });
  const of = core({ conversations });
  const { result } = renderHook(() => useLeftWork(of, "ada", true));

  await waitFor(() => expect(conversations).toHaveBeenCalled());
  expect(result.current.items).toEqual([]);
});

test("reads nothing of workers where they are not on", async () => {
  const keptWorkers = vi.fn(async () => []);
  const of = core({ keptWorkers });
  const { result } = renderHook(() => useLeftWork(of, "ada", false));

  await waitFor(() => expect(result.current.items).toEqual([]));
  expect(keptWorkers).not.toHaveBeenCalled();
});

test("counts the repositories not known to be saved", async () => {
  const clone = (over: object) => ({
    path: "app",
    reasons: [],
    unreadable: false,
    ...over,
  });
  const of = core({
    workerLeft: async () => ({
      unknown: false,
      bytes: 1,
      files: [],
      moreFiles: false,
      clones: [
        clone({}),
        clone({ reasons: ["dirty"] }),
        clone({ unreadable: true }),
      ],
      checked: "seen",
    }),
  });
  const { result } = renderHook(() => useLeftWork(of, "ada", true));

  await expect(result.current.look("gone")).resolves.toMatchObject({
    unsaved: 2,
  });
});

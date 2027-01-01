import { act, cleanup, renderHook, waitFor } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { SEATS_CHANGED } from "./applications";
import type { ArrivalsCalls } from "./arrivalsPort";
import { TASK_CHANGED } from "../core/tasks";
import { useYoursCount } from "./waiting";

afterEach(cleanup);

const row = (id: string, link: string, turn: string) => ({
  id,
  at: "2027-01-01T00:00:00Z",
  kind: "request",
  link,
  of: { type: "request", id },
  turn,
  reply: "none",
  preview: "read",
});

const task = (id: string) => ({
  id,
  org: "",
  title: id,
  mine: true,
  stage: "yours",
  status: "todo",
  last: { id: "e1", at: "2027-01-01T00:00:00Z" },
  requestedBy: { id: "me", name: "Me", bot: false },
});

const calls = (
  rows: () => object[],
  mine: object[] = [],
  orgs: object[] = [],
) =>
  ({
    // What garam counts is not what is listed.
    list: async () => ({ rows: rows(), yours: 9, orgs }),
    tasks: { list: async () => ({ tasks: mine }) },
  }) as unknown as ArrivalsCalls;

test("counts the lines of the reader's turn as the Inbox does", async () => {
  const partial = vi.fn();
  const read = calls(
    () => [
      row("a", "page/p1", "yours"),
      // Two rows of one link are one line.
      row("b", "page/p1", "yours"),
      row("c", "task:t1", ""),
      row("d", "page/p2", ""),
    ],
    // One is the line of its row, and one has no row.
    [task("t1"), task("t2")],
  );
  const { result } = renderHook(() => useYoursCount(read, "inbox", partial));
  await waitFor(() => expect(result.current).toBe(3));
  expect(partial).toHaveBeenLastCalledWith(false);
});

test("says when a part of what waits was not read", async () => {
  const partial = vi.fn();
  const read = calls(
    () => [row("a", "page/p1", "yours")],
    [],
    [{ org: "o1", name: "Acme", state: "moving" }],
  );
  const { result } = renderHook(() => useYoursCount(read, "inbox", partial));
  await waitFor(() => expect(result.current).toBe(1));
  expect(partial).toHaveBeenLastCalledWith(true);
});

test.each([TASK_CHANGED, SEATS_CHANGED])(
  "reads the count again at %s",
  async (event) => {
    let waiting = [row("a", "page/p1", "yours")];
    const read = calls(() => waiting);
    const { result } = renderHook(() => useYoursCount(read, "inbox"));
    await waitFor(() => expect(result.current).toBe(1));

    waiting = [];
    act(() => void dispatchEvent(new Event(event)));
    await waitFor(() => expect(result.current).toBe(0));
  },
);

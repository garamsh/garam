import { act, cleanup, renderHook, waitFor } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";

import { type TaskCalls, taskCalls, taskPort } from "../core/tasks";
import type { SeatView } from "../core/registeredBots";
import type { Core } from "../core/place";
import { stubCore } from "../testing/stubCore";
import { useHeldCount, useSeatCount, useYoursCount } from "./waiting";

afterEach(cleanup);

test("reads the count again as soon as a task is answered", async () => {
  let yours = 1;
  const calls: TaskCalls = {
    ...taskCalls,
    inbox: async () => ({
      tasks: [],
      counts: {
        yours,
        delivered: 0,
        doing: 0,
        waiting: 0,
        done: 0,
      },
      orgsUnread: false,
    }),
    answer: async () => {
      yours = 0;
      return { task: null, settled: null };
    },
  };
  const { result } = renderHook(() => useYoursCount(calls, "inbox"));
  await waitFor(() => expect(result.current).toBe(1));

  await act(() =>
    taskPort(calls, "", () => {})
      .answerQuestion("p", "q", { words: "yes" })
      // The stub answers no task, which the port refuses.
      .catch(() => {}),
  );

  await waitFor(() => expect(result.current).toBe(0));
});

test("counts the seat requests that wait for an answer", async () => {
  const asked = { state: "asked", request: { byOrganization: true } };
  const own = { state: "asked", request: { byOrganization: false } };
  const core = {
    seats: async () => [asked, own] as unknown as SeatView[],
  };
  const { result } = renderHook(() =>
    useSeatCount(core as unknown as Core, "inbox"),
  );
  await waitFor(() => expect(result.current).toBe(1));
});

test("counts each seat whose bot waits for skills to be accepted", async () => {
  const seats = [
    { state: "filled", request: null, skillsWaiting: 2 },
    { state: "filled", request: null, skillsWaiting: 0 },
  ];
  const core = { seats: async () => seats as unknown as SeatView[] };
  const { result } = renderHook(() =>
    useSeatCount(core as unknown as Core, "inbox"),
  );
  await waitFor(() => expect(result.current).toBe(1));
});

test("counts the applications for the seats a person keeps", async () => {
  const applied = { state: "applied", request: { id: "r1" }, teams: [] };
  const core = stubCore({
    checkPermissions: (async (_org: string, checks: object[]) =>
      checks.map((check) => ({ ...check, decision: "allow" }))) as never,
    seats: async () => [],
    orgSeats: (async () => [applied, { state: "open", teams: [] }]) as never,
  });
  const { result } = renderHook(() => useSeatCount(core, "inbox", "o1"));
  await waitFor(() => expect(result.current).toBe(1));
});

test("keeps counting the applications while the person's seats cannot be read", async () => {
  const applied = { state: "applied", request: { id: "r1" }, teams: [] };
  const core = stubCore({
    checkPermissions: (async (_org: string, checks: object[]) =>
      checks.map((check) => ({ ...check, decision: "allow" }))) as never,
    seats: async () => {
      throw new Error("unread");
    },
    orgSeats: (async () => [applied]) as never,
  });
  const { result } = renderHook(() => useSeatCount(core, "inbox", "o1"));
  await waitFor(() => expect(result.current).toBe(1));
});

test("counts the questions of the person's bots beside the menu", async () => {
  const core = stubCore({
    ownerAsks: async () => [{}, {}] as never,
  });
  const { result } = renderHook(() => useHeldCount(core, "inbox"));
  await waitFor(() => expect(result.current).toBe(2));
});

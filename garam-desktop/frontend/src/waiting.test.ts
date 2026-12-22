import { act, cleanup, renderHook, waitFor } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";

import { type TaskCalls, taskCalls, taskPort } from "./tasks";
import { useYoursCount } from "./waiting";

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

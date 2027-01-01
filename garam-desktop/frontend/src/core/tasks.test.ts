import { afterEach, expect, test, vi } from "vitest";

import { answeredInTime, TASK_WAIT } from "./tasks";

afterEach(() => vi.useRealTimers());

test("a refusal carries the status and the code the core put in its cause", async () => {
  const error = new Error("refused", {
    cause: { status: 409, code: "errand.over" },
  });

  await expect(answeredInTime(Promise.reject(error))).rejects.toMatchObject({
    status: 409,
    code: "errand.over",
  });
});

test("a call the core does not answer in time is refused with status 0", async () => {
  vi.useFakeTimers();
  const waiting = expect(
    answeredInTime(new Promise(() => {})),
  ).rejects.toMatchObject({ status: 0 });

  await vi.advanceTimersByTimeAsync(TASK_WAIT);

  await waiting;
});

test("a call that waited too long is cancelled", async () => {
  vi.useFakeTimers();
  const cancel = vi.fn();
  const work = Object.assign(new Promise<never>(() => {}), { cancel });
  const waiting = expect(answeredInTime(work)).rejects.toThrow();

  await vi.advanceTimersByTimeAsync(TASK_WAIT);

  await waiting;
  expect(cancel).toHaveBeenCalledOnce();
});

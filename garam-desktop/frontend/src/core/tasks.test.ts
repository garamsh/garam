import { QuestionSettled } from "@garam/design/cowork/port/port";
import { afterEach, expect, test, vi } from "vitest";

import type * as document from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/document";
import {
  answeredInTime,
  TASK_WAIT,
  taskCalls,
  type TaskCalls,
  taskPort,
} from "./tasks";

afterEach(() => vi.useRealTimers());

const person = { grn: "grn:user:u-1", name: "sam" };

const question = {
  id: "q1",
  text: "Ship it?",
  buttons: [],
  by: person,
  at: "2026-12-22T09:00:00Z",
  yours: false,
  answer: { words: "Yes", by: person, at: "2026-12-22T10:00:00Z" },
} as unknown as document.TaskQuestion;

const port = (over: Partial<TaskCalls>) =>
  taskPort({ ...taskCalls, ...over }, "acme", () => {});

test("a refusal carries the status and the code the core put in its cause", async () => {
  const error = new Error("refused", {
    cause: { status: 409, code: "cowork.task.moved" },
  });
  const p = port({ task: () => Promise.reject(error) });

  await expect(p.getTask("p")).rejects.toMatchObject({
    status: 409,
    code: "cowork.task.moved",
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

test("an answer to a question that takes none throws it as it stands", async () => {
  const p = port({ answer: () => Promise.resolve({ settled: question }) });

  const thrown = await p.answerQuestion("p", "q1", { words: "No" }).then(
    () => undefined,
    (error: unknown) => error,
  );

  expect(thrown).toBeInstanceOf(QuestionSettled);
  expect((thrown as QuestionSettled).question.answer).toMatchObject({
    words: "Yes",
    at: Date.parse("2026-12-22T10:00:00Z"),
  });
});

test("the port asks of the space it was made over", async () => {
  const pageTasks = vi.fn(() => Promise.resolve([]));
  const keepReply = vi.fn(() => Promise.resolve());
  const p = port({ pageTasks, keepReply });

  await p.listPageTasks("p");
  await p.keepReply("a key/with spaces", "text");

  expect(pageTasks).toHaveBeenCalledWith("acme", "p");
  expect(keepReply).toHaveBeenCalledWith("acme", "a key/with spaces", "text");
});

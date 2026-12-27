import { expect, test } from "vitest";

import {
  Kind as MessageKind,
  State,
} from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/message";
import { activity } from "./activity";
import { type Entry, type Event, EventKind, TaskState } from "../core/hub";

const entry = (id: string, over: Partial<Entry>): Entry => ({
  id,
  kind: MessageKind.KindChat,
  sender: "owner",
  recipient: "ada",
  group: "",
  body: "Hello",
  repliedTo: "",
  Card: "",
  sentAt: "2026-12-11T10:00:00Z",
  state: State.StateSent,
  task: TaskState.TaskDone,
  ...over,
});

const event = (task: string, kind: EventKind, at: string): Event => ({
  id: `${task}-${kind}-${at}`,
  kind,
  sender: "ada",
  task,
  tool: "send_chat",
  body: "",
  at,
});

const start = (task: string) =>
  event(task, EventKind.EventWorkerStart, "2026-12-11T10:00:00Z");

const answer = entry("9", {
  sender: "ada",
  recipient: "owner",
  repliedTo: "1",
  Card: "",
  sentAt: "2026-12-11T10:00:30Z",
  task: TaskState.$zero,
});

test("puts finished work above its answer, timed from its start", () => {
  const found = activity([entry("1", {}), answer], [start("1")], "ada", true);

  expect(found.above.get("9")).toEqual({
    question: "1",
    steps: [],
    seconds: 30,
  });
  expect(found.below.size).toBe(0);
});

test("keeps the steps of work that was not answered under its question", () => {
  const used = event("1", EventKind.EventToolUse, "2026-12-11T10:00:10Z");

  const found = activity(
    [entry("1", { task: TaskState.TaskFailed })],
    [start("1"), used],
    "ada",
    true,
  );

  expect(found.below.get("1")).toEqual({ question: "1", steps: [used] });
  expect(found.above.size).toBe(0);
});

test("says nothing of finished work it knows no time or step of", () => {
  const found = activity([entry("1", {}), answer], [], "ada", true);

  expect(found.above.size + found.below.size).toBe(0);
});

test("tells work started, work waiting to start and work queued behind it apart", () => {
  const given = { task: TaskState.TaskGiven };
  const pending = { task: TaskState.TaskPending };

  const started = activity(
    [entry("1", given), entry("2", pending)],
    [start("1")],
    "ada",
    true,
  );
  const not = activity([entry("1", pending)], [], "ada", true);

  expect(started.below.get("1")).toMatchObject({
    state: "working",
    since: "2026-12-11T10:00:00Z",
  });
  expect(started.below.get("2")).toMatchObject({ state: "queued" });
  expect(not.below.get("1")).toMatchObject({ state: "waiting" });
});

test("does not call a started task worked once its bot holds none", () => {
  const found = activity(
    [entry("1", { task: TaskState.TaskGiven })],
    [start("1")],
    "ada",
    false,
  );

  expect(found.below.get("1")).toMatchObject({ state: "waiting" });
});

test("draws no line for a started task where the bot's work is not known", () => {
  const found = activity(
    [
      entry("1", { task: TaskState.TaskGiven }),
      entry("2", { task: TaskState.TaskPending }),
    ],
    [start("1")],
    "ada",
    undefined,
  );

  expect(found.below.has("1")).toBe(false);
  expect(found.below.get("2")).toMatchObject({ state: "queued" });
});

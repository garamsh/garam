import { expect, test } from "vitest";

import { type Entry, TaskState } from "../core/hub";
import { ANSWER_MS, NOTICES, unanswered } from "./unanswered";

const SENT = "2026-12-21T09:00:00Z";
const at = Date.parse(SENT);

const entry = (id: string, sender: string, repliedTo = ""): Entry =>
  ({
    id,
    sender,
    repliedTo,
    body: `message ${id}`,
    sentAt: SENT,
    task: TaskState.$zero,
  }) as Entry;
const mine = (id: string) => entry(id, "owner");
const reply = (id: string, to = "") => entry(id, "bot", to);
const [notice] = [...NOTICES];

test("waits five minutes for a bot on a cluster, then marks the message", () => {
  const before = unanswered([mine("1")], true, at);
  expect(before).toMatchObject({ waiting: true, next: at + ANSWER_MS });
  expect(before.marks.size).toBe(0);

  const after = unanswered([mine("1")], true, at + ANSWER_MS);
  expect(after).toMatchObject({ waiting: false });
  expect([...after.marks]).toEqual([["1", "late"]]);
});

test("holds Send again from a message queued behind a newer one", () => {
  const { marks } = unanswered([mine("1"), mine("2")], true, at + ANSWER_MS);
  expect([...marks]).toEqual([
    ["2", "late"],
    ["1", "queued"],
  ]);
});

test("marks at once what a notice answered or a later reply passed by", () => {
  const noticed = { ...reply("3", "2"), body: notice };

  expect([
    ...unanswered([mine("1"), mine("2"), noticed], true, at).marks,
  ]).toEqual([
    ["2", "lost"],
    ["1", "lost"],
  ]);
});

test("reads a bot here by its tasks alone", () => {
  const failed = { ...mine("1"), task: TaskState.TaskFailed };

  expect([
    ...unanswered([failed, mine("2"), reply("3", "2")], false, at).marks,
  ]).toEqual([["1", "failed"]]);
});

test("keeps the mark of a message a later one only words alike", () => {
  const failed = { ...mine("1"), body: "go on", task: TaskState.TaskFailed };
  const later = { ...mine("2"), body: "go on" };

  expect([...unanswered([failed, later], false, at).marks]).toEqual([
    ["1", "failed"],
  ]);
});

test("keeps the mark of a message a later one quotes in other words", () => {
  const failed = { ...mine("1"), task: TaskState.TaskFailed };
  const quoting = entry("2", "owner", "1");

  expect([...unanswered([failed, quoting], false, at).marks]).toEqual([
    ["1", "failed"],
  ]);
});

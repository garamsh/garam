import { describe, expect, it } from "vitest";

import type { TaskSummary } from "../model";
import { NO_NARROW, narrowed, sorted } from "../rows";
import { task } from "./records";

const names = (tasks: TaskSummary[]) => tasks.map((one) => one.id);

describe("narrowed", () => {
  const tasks = [
    task({ id: "a", title: "Refunds" }),
    task({ id: "b", assignee: { id: "j", name: "Jin", bot: true } }),
    task({ id: "c", stage: "waiting" }),
  ];

  it("finds by title and by person", () => {
    expect(names(narrowed(tasks, { ...NO_NARROW, search: "refu" }))).toEqual([
      "a",
    ]);
    expect(names(narrowed(tasks, { ...NO_NARROW, search: "jin" }))).toEqual([
      "b",
    ]);
  });

  it("keeps what each filter names", () => {
    expect(names(narrowed(tasks, { ...NO_NARROW, stage: "waiting" }))).toEqual([
      "c",
    ]);
    expect(names(narrowed(tasks, { ...NO_NARROW, assignee: "j" }))).toEqual([
      "b",
    ]);
  });
});

describe("sorted", () => {
  it("lists the reader's turn first and ties by the last change", () => {
    const tasks = [
      task({ id: "sent", stage: "delivered" }),
      task({ id: "old", stage: "doing", changed: "2026-12-01" }),
      task({ id: "new", stage: "doing", changed: "2026-12-02" }),
      task({ id: "mine", stage: "yours" }),
    ];
    expect(names(sorted(tasks, { by: "stage", down: false }))).toEqual([
      "mine",
      "new",
      "old",
      "sent",
    ]);
  });

  it("puts a task with no day after those with one", () => {
    const tasks = [task({ id: "a" }), task({ id: "b", due: "2027-01-01" })];
    expect(names(sorted(tasks, { by: "due", down: false }))).toEqual([
      "b",
      "a",
    ]);
  });
});

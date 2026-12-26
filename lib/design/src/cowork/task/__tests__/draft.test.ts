import { describe, expect, it } from "vitest";

import type { TaskButton, TaskDraft } from "../../port/model";
import { problemOf, taskOf } from "../draft";

const button = (label: string, kind: TaskButton["kind"] = "default") => ({
  label,
  kind,
});
const draft = (over: Partial<TaskDraft> = {}): TaskDraft => ({
  id: "d",
  writer: "me team",
  page: "pg",
  after: { id: "a", text: "", at: 0 },
  title: "Deploy",
  assignee: "loa",
  text: "Ship it?",
  buttons: [button("Yes"), button("No")],
  ...over,
});
const labels = (n: number) =>
  Array.from({ length: n }, (_, i) => button(`b${i}`));

describe("what keeps a new task from being sent", () => {
  it("lets one within the limits go", () => {
    expect(problemOf(draft(), "me")).toBeUndefined();
    expect(problemOf(draft({ buttons: labels(6) }), "me")).toBeUndefined();
    // 200 characters that are 400 UTF-16 units.
    expect(problemOf(draft({ text: "🙂".repeat(200) }), "me")).toBeUndefined();
    expect(
      problemOf(
        draft({ buttons: [button("A", "primary"), button("B", "danger")] }),
        "me",
      ),
    ).toBeUndefined();
  });

  it.each([
    ["buttonsMany", { buttons: labels(7) }],
    ["questionLong", { text: "가".repeat(201) }],
    ["questionEmpty", { text: "  " }],
    [
      "primaryTwice",
      { buttons: [button("A", "primary"), button("B", "primary")] },
    ],
    ["labelTwice", { buttons: [button("A"), button(" A ")] }],
    ["labelEmpty", { buttons: [button(" ")] }],
    ["labelLong", { buttons: [button("가".repeat(41))] }],
    ["askSelf", { assignee: "me" }],
    ["titleLong", { title: "가".repeat(101) }],
    ["empty", { title: "", text: "", buttons: [] }],
  ] as const)("says %s", (problem, over) => {
    expect(problemOf(draft(over as Partial<TaskDraft>), "me")).toBe(problem);
  });

  it("holds a task without buttons to no question's limits", () => {
    const long = draft({
      text: "가".repeat(500),
      buttons: [],
      assignee: "me",
    });
    expect(problemOf(long, "me")).toBeUndefined();
  });
});

describe("the task a draft is sent as", () => {
  it("asks its text where it has buttons, under the page it was written on", () => {
    expect(taskOf(draft({ buttons: [button(" Yes ", "primary")] }))).toEqual({
      title: "Deploy",
      assignee: "loa",
      parent: "pg",
      ask: { text: "Ship it?", buttons: [button("Yes", "primary")] },
    });
  });

  it("has its text as its body where it has none", () => {
    expect(taskOf(draft({ buttons: [] }))).toEqual({
      title: "Deploy",
      assignee: "loa",
      parent: "pg",
      body: "Ship it?",
    });
  });
});

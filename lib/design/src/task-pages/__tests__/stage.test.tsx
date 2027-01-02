import { render } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { type TaskPagesEnv, TaskPagesProvider } from "../env";
import type { Stage, TaskStart } from "../model";
import { StageMark } from "../stage";

const env: TaskPagesEnv = {
  t: (word, values) =>
    values ? `${word} ${Object.values(values).join(" ")}` : word,
  when: (at) => at,
  due: (day) => day,
  language: "en",
  why: String,
  openLink: () => {},
};

// The words and the ring drawn for a task.
function drawn(stage: Stage, start?: TaskStart) {
  const { container, unmount } = render(
    <TaskPagesProvider env={env}>
      <StageMark stage={stage} start={start} />
    </TaskPagesProvider>,
  );
  const ring = container.querySelector("svg")?.getAttribute("data-stage");
  const said = [ring, container.textContent];
  unmount();
  return said;
}

const now = new Date(2027, 0, 2, 14, 41);
const ago = (ms: number) => new Date(now.getTime() - ms).toISOString();

describe("StageMark", () => {
  beforeEach(() => {
    vi.useFakeTimers();
    vi.setSystemTime(now);
  });
  afterEach(() => {
    vi.useRealTimers();
  });

  it("counts the whole minutes a bot has been at work", () => {
    const since = ago(12 * 60_000 + 59_000);
    expect(drawn("delivered", { state: "running", since })).toEqual([
      "doing",
      "taskPages.start.workingFor 12",
    ]);
    for (const start of [
      { state: "running", since: ago(59_000) },
      { state: "running" },
    ])
      expect(drawn("doing", start)).toEqual([
        "doing",
        "taskPages.start.working",
      ]);
  });

  it("says what holds one that waits", () => {
    const said = (reason?: string, until?: string) =>
      drawn("delivered", { state: "waiting", reason, until });
    expect(said("starting")).toEqual(["waiting", "taskPages.start.preparing"]);
    expect(said("turn")).toEqual(["waiting", "taskPages.start.turn"]);
    expect(said("away")).toEqual(["waiting", "taskPages.start.away"]);
    expect(said("limit", new Date(2027, 0, 2, 16, 0).toISOString())).toEqual([
      "waiting",
      "taskPages.start.limit 16:00",
    ]);
    for (const reason of [undefined, "limit", "not_known_here"])
      expect(said(reason)).toEqual(["waiting", "taskPages.start.waiting"]);
  });

  it("leaves the stage where it says it all", () => {
    const start = { state: "running" };
    expect(drawn("yours", start)).toEqual(["yours", "taskPages.stage.yours"]);
    expect(drawn("done", start)).toEqual(["done", "taskPages.stage.done"]);
    for (const state of ["cut_off", "set_aside", "not_known_here"])
      expect(drawn("doing", { state })).toEqual([
        "doing",
        "taskPages.stage.doing",
      ]);
    // The control: the same stage with a state that is drawn.
    expect(drawn("doing", start)).toEqual(["doing", "taskPages.start.working"]);
  });
});

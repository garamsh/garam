import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { describe, expect, it, vi } from "vitest";

import { type TaskPagesEnv, TaskPagesProvider } from "../env";
import type { TaskSummary } from "../model";
import { TaskOverview } from "../overview";
import { NO_NARROW } from "../rows";
import { person, task } from "./records";

const env: TaskPagesEnv = {
  t: (word, values) =>
    values ? `${word} ${Object.values(values).join(" ")}` : word,
  when: (at) => at,
  due: (day) => day,
  language: "en",
  why: (error) => (error as Error).message,
  openLink: vi.fn(),
};

const of = (id: string, over: Partial<TaskSummary>) =>
  task({ id, title: id, ...over });

const TASKS = [
  of("later", { stage: "delivered" }),
  of("mine", { stage: "yours", deletes: true }),
  of("helped", { helpers: [person("Jin", true)] }),
  of("asked", { stage: "waiting", requestedBy: person("Roa", true) }),
  of("finished", { stage: "done" }),
];

function show(tasks: readonly TaskSummary[] = TASKS) {
  const open = vi.fn();
  const remove = vi.fn();
  function Held() {
    const [narrow, setNarrow] = useState(NO_NARROW);
    return (
      <TaskOverview
        tasks={tasks}
        busy={new Set()}
        narrow={narrow}
        setNarrow={setNarrow}
        open={open}
        move={vi.fn()}
        remove={remove}
      />
    );
  }
  render(
    <TaskPagesProvider env={env}>
      <Held />
    </TaskPagesProvider>,
  );
  return { open, remove };
}

const titles = () =>
  screen
    .queryAllByRole("button", { name: /^taskPages\.stage\./ })
    .map((row) => row.dataset.row);

describe("TaskOverview", () => {
  it("groups what is open, the reader's turn first", () => {
    show();
    expect(titles()).toEqual(["mine", "helped", "later", "asked"]);
    expect(
      screen.getAllByRole("region").map((group) => group.ariaLabel),
    ).toEqual([
      "taskPages.stage.yours",
      "taskPages.stage.doing",
      "taskPages.stage.delivered",
      "taskPages.stage.waiting",
    ]);
  });

  it("shows what is done under its own tab", async () => {
    show();
    await userEvent.click(screen.getByRole("tab", { name: "taskPages.done" }));
    expect(titles()).toEqual(["finished"]);
  });

  it("narrows to whoever helps as to whoever is responsible", async () => {
    show();
    await userEvent.click(
      screen.getByRole("button", { name: "taskPages.filter.assignee" }),
    );
    await userEvent.click(screen.getByRole("menuitemradio", { name: "Jin" }));
    expect(titles()).toEqual(["helped"]);
  });

  it("says what was chosen behind the button, and takes it off", async () => {
    show();
    await userEvent.click(
      screen.getByRole("button", { name: "taskPages.filter.more" }),
    );
    await userEvent.click(screen.getByRole("menuitemradio", { name: "Roa" }));
    expect(titles()).toEqual(["asked"]);
    await userEvent.click(
      screen.getByRole("button", { name: "taskPages.filter.clear Roa" }),
    );
    expect(titles()).toHaveLength(4);
  });

  it("searches in place of the filters until Escape", async () => {
    show();
    await userEvent.click(
      screen.getByRole("button", { name: "taskPages.search" }),
    );
    await userEvent.type(screen.getByRole("searchbox"), "help");
    expect(titles()).toEqual(["helped"]);
    expect(screen.queryByRole("tab")).toBeNull();
    await userEvent.keyboard("{Escape}");
    expect(screen.queryByRole("searchbox")).toBeNull();
    expect(titles()).toHaveLength(4);
  });

  it("deletes from a line's menu only after asking", async () => {
    const { open, remove } = show();
    await userEvent.click(
      screen.getByRole("button", { name: "taskPages.more" }),
    );
    await userEvent.click(
      screen.getByRole("menuitem", { name: "taskPages.delete" }),
    );
    expect(remove).not.toHaveBeenCalled();
    await userEvent.click(
      screen.getByRole("button", { name: "taskPages.delete" }),
    );
    expect(remove).toHaveBeenCalledWith(TASKS[1]);
    expect(open).not.toHaveBeenCalled();
  });

  it("draws 50 lines until more are asked for, counting them all", async () => {
    show(Array.from({ length: 60 }, (_, n) => of(`t${n}`, {})));
    expect(titles()).toHaveLength(50);
    expect(screen.getByText("60")).toBeInTheDocument();
    await userEvent.click(
      screen.getByRole("button", { name: "taskPages.next" }),
    );
    expect(titles()).toHaveLength(60);
  });
});

import { render, screen, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import type { Party, Task } from "../../cowork/port/model";
import { TaskList } from "../task-list";

const me: Party = { id: "u/me", name: "Me", bot: false };
const ann: Party = { id: "u/ann", name: "Ann", bot: false };

const task = (over: Partial<Task>) =>
  ({
    org: "acme",
    page: "p",
    title: "Quote",
    stage: "doing",
    status: "doing",
    assignee: me,
    requestedBy: ann,
    questions: 0,
    last: { id: "", move: "take", by: me, at: 0 },
    ...over,
  }) as Task;

type Props = Parameters<typeof TaskList>[0];

function show({ done, ...over }: Partial<Props> = {}) {
  return render(
    <TaskList
      t={(word) => word}
      keyOf={(one) => one.page}
      viewer={() => me.id}
      spaceName={() => "Acme"}
      botAvatar={() => null}
      when={() => null}
      select={() => {}}
      tasks={[]}
      failed={false}
      loading={<span>reading</span>}
      {...over}
      done={{ open: true, toggle: () => {}, ...done }}
    />,
  );
}

const doneList = () =>
  screen.getByRole("list", { name: "cowork.task.stage.done" });

describe("the done tasks, once opened", () => {
  it("are listed under what was answered, or as done", () => {
    show({
      done: {
        open: true,
        toggle: () => {},
        tasks: [
          task({ page: "a", stage: "done" }),
          task({
            page: "b",
            stage: "done",
            answered: { id: "q", answer: { label: "Approved" } },
          } as Partial<Task>),
        ],
      },
    });
    const [plain, answered] = within(doneList()).getAllByRole("button");
    expect(plain).toHaveTextContent("cowork.task.stage.done");
    expect(answered).toHaveTextContent("Approved");
    expect(screen.queryByText("reading")).toBeNull();
  });

  it("are on their way until the read answers", () => {
    show();
    expect(screen.getByText("reading")).toBeInTheDocument();
  });

  it("are not on their way once the read failed", () => {
    show({ done: { open: true, toggle: () => {}, failed: true } });
    expect(screen.queryByText("reading")).toBeNull();
    expect(screen.queryByText("tasks.noDone")).toBeNull();
  });

  it("say that there are none", () => {
    show({ done: { open: true, toggle: () => {}, tasks: [] } });
    expect(screen.getByRole("note")).toHaveTextContent("tasks.noDone");
  });
});

describe("the open tasks", () => {
  const folded = { open: false, toggle() {} };

  it("are on their way until the read answers", () => {
    show({ tasks: undefined, done: folded });
    expect(screen.getByText("reading")).toBeInTheDocument();
    expect(screen.queryByText("tasks.noTasks")).toBeNull();
  });

  it("say that there are none", () => {
    show({ done: folded });
    expect(screen.getByText("tasks.noTasks")).toBeInTheDocument();
    expect(screen.queryByText("reading")).toBeNull();
  });

  it("are not on their way once the read failed", () => {
    show({
      tasks: undefined,
      failed: true,
      notes: <p>unread</p>,
      done: folded,
    });
    expect(screen.queryByText("reading")).toBeNull();
    expect(screen.queryByText("tasks.noTasks")).toBeNull();
    expect(screen.getByText("unread")).toBeInTheDocument();
  });

  it.each([
    ["waiting", "cowork.task.stage.waiting"],
    ["delivered", "cowork.task.stage.delivered"],
    ["doing", "tasks.row.working"],
  ] as const)("say of one that is %s why it is there", (stage, word) => {
    show({ tasks: [task({ stage })], done: { open: false, toggle() {} } });
    expect(screen.getByRole("button", { name: /Quote/ })).toHaveTextContent(
      word,
    );
  });
});

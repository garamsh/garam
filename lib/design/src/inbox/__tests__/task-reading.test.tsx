import { screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState, type ComponentProps } from "react";
import { describe, expect, it, vi } from "vitest";

import { mount } from "../../testing/cowork";
import { makeQuestion, makeTask, taskEnv } from "../../testing/cowork-tasks";
import { InboxTaskReading } from "../task-reading";

type Props = ComponentProps<typeof InboxTaskReading>;

function Pane(props: Partial<Props>) {
  const [place, setPlace] = useState<HTMLDivElement | null>(null);
  return (
    <InboxTaskReading
      t={(word) => word}
      task={makeTask("pg", { stage: "waiting", moves: [] })}
      questions={[]}
      changed={() => {}}
      avatar={null}
      name="Loa"
      moving={false}
      move={() => {}}
      putOff={() => {}}
      footPlace={place}
      setFootPlace={setPlace}
      {...props}
    />
  );
}

const pane = (props: Partial<Props> = {}) =>
  mount(<Pane {...props} />, { tasks: taskEnv() });

const button = (name: string) => screen.queryByRole("button", { name });

describe("a task read beside the list", () => {
  it("offers only the moves the task offers the person", async () => {
    const move = vi.fn();
    pane({
      task: makeTask("pg", { stage: "waiting", moves: ["finish"] }),
      move,
    });
    expect(button("tasks.reopen")).toBeNull();
    expect(button("tasks.later")).toBeNull();
    await userEvent.click(button("tasks.finish")!);
    expect(move).toHaveBeenCalledWith("finish");
  });

  it("puts off a task that is the person's turn, and brings one back", async () => {
    const putOff = vi.fn();
    pane({ task: makeTask("pg", { stage: "yours", moves: [] }), putOff });
    await userEvent.click(button("tasks.later")!);
    expect(putOff).toHaveBeenCalled();
  });

  it("says a task put off can be brought back", () => {
    pane({ task: makeTask("pg", { stage: "waiting", later: 1, moves: [] }) });
    expect(button("tasks.resume")).not.toBeNull();
    expect(button("tasks.later")).toBeNull();
  });

  it("presses no move while one is on its way", () => {
    pane({
      task: makeTask("pg", { stage: "yours", moves: ["finish"] }),
      moving: true,
    });
    expect(button("tasks.finish")).toBeDisabled();
    expect(button("tasks.later")).toBeDisabled();
  });

  it("names a task with no title, and says why a move failed", () => {
    pane({
      task: makeTask("pg", { title: "", moves: [] }),
      problem: "denied",
    });
    expect(
      screen.getByRole("heading", { name: "tasks.untitled" }),
    ).toBeDefined();
    expect(screen.getByRole("alert")).toHaveTextContent(
      "cowork.task.task.failed.denied",
    );
  });

  it("takes the answer of the question the foot names there", () => {
    const first = makeQuestion("q-1", { buttons: [] });
    const second = makeQuestion("q-2", { buttons: [] });
    pane({
      questions: [first, second],
      foot: { answers: "q-2", label: (by) => `to ${by.name}` },
    });
    const boxes = screen.getAllByRole("textbox");
    expect(boxes.map((box) => box.getAttribute("aria-label"))).toEqual([
      "question.otherwise",
      `to ${second.by.name}`,
    ]);
  });
});

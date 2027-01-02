import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";

import { type TaskPagesEnv, TaskPagesProvider } from "../env";
import type { TaskPort } from "../port";
import { TaskSide } from "../side";
import { detail, person } from "./records";

const env: TaskPagesEnv = {
  t: (word, values) =>
    values ? `${word} ${Object.values(values).join(" ")}` : word,
  when: (at) => at,
  due: (day) => day,
  language: "en",
  why: (error) => (error as Error).message,
  openLink: vi.fn(),
};

const task = detail({
  assignee: person("Jin", true),
  helpers: [person("Mina", true)],
  moves: ["finish"],
  source: { kind: "page", title: "Payments" },
});

function show(move = vi.fn(async () => [])) {
  const port = {
    get: vi.fn(async () => task),
    documents: vi.fn(async () => []),
    move,
  } as unknown as TaskPort;
  const close = vi.fn();
  render(
    <TaskPagesProvider env={env}>
      <TaskSide port={port} id="t" resizeLabel="resize" close={close} />
    </TaskPagesProvider>,
  );
  return { port, close };
}

describe("TaskSide", () => {
  it("shows who is responsible and who helps, and where it came from", async () => {
    show();
    expect(await screen.findByText("taskPages.responsible")).toBeVisible();
    expect(screen.getByText("Jin")).toBeInTheDocument();
    expect(screen.getByText("Mina")).toBeInTheDocument();
    expect(screen.getByText("Payments")).toBeInTheDocument();
    expect(screen.queryByRole("navigation")).toBeNull();
  });

  it("finishes the task through the port", async () => {
    const { port } = show();
    await userEvent.click(
      await screen.findByRole("button", { name: "taskPages.move.finish" }),
    );
    expect(port.move).toHaveBeenCalledWith(task, "finish", undefined);
  });

  it("closes by its button, and by Escape outside a box being written in", async () => {
    const { close } = show();
    await userEvent.type(await screen.findByRole("textbox"), "half{Escape}");
    expect(close).not.toHaveBeenCalled();
    await userEvent.click(
      screen.getByRole("button", { name: "taskPages.close" }),
    );
    expect(close).toHaveBeenCalledTimes(1);
    screen.getByRole("button", { name: "taskPages.close" }).focus();
    await userEvent.keyboard("{Escape}");
    expect(close).toHaveBeenCalledTimes(2);
  });
});

import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";

import { BotTasks } from "../bot-tasks";
import { type TaskPagesEnv, TaskPagesProvider } from "../env";
import type { TaskRead, TaskSummary } from "../model";
import type { TaskPort } from "../port";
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

const jin = person("Jin", true);
const bot = { grn: jin.id, name: jin.name };

function show(read: TaskRead, onGive?: () => void) {
  const onOpen = vi.fn();
  const port = { list: vi.fn(async () => read) } as unknown as TaskPort;
  render(
    <TaskPagesProvider env={env}>
      <BotTasks port={port} bot={bot} onOpen={onOpen} onGive={onGive} />
    </TaskPagesProvider>,
  );
  return onOpen;
}

const of = (id: string, over: Partial<TaskSummary>) =>
  task({ id, title: id, assignee: person("Roa", true), ...over });

describe("BotTasks", () => {
  it("lists the open tasks the bot has or helps with, and no other", async () => {
    const onOpen = show({
      tasks: [
        of("mine", { assignee: jin }),
        of("helped", { helpers: [jin] }),
        of("finished", { assignee: jin, stage: "done" }),
        of("another", {}),
      ],
      unread: [],
    });
    await userEvent.click(await screen.findByRole("button", { name: /mine/ }));
    expect(onOpen).toHaveBeenCalledWith("mine");
    expect(screen.getByRole("button", { name: /helped/ })).toHaveTextContent(
      "Roa, Jin",
    );
    expect(screen.queryByRole("button", { name: /finished/ })).toBeNull();
    expect(screen.queryByRole("button", { name: /another/ })).toBeNull();
    expect(screen.queryByText("taskPages.assignTo")).toBeNull();
  });

  it("names the reader, and the chat a task came from", async () => {
    show({
      tasks: [
        of("t", {
          helpers: [jin, { ...person("Sam"), you: true }],
          source: { kind: "chat", with: "로아" },
        }),
      ],
      unread: [],
    });
    const row = await screen.findByRole("button", { name: /t/ });
    expect(row).toHaveTextContent("Roa, Jin, taskPages.you");
    expect(row).toHaveTextContent("taskPages.source.chatWith 로아 와");
  });

  it("says nothing is counted where part was not read", async () => {
    show(
      { tasks: [], unread: [{ id: "o", name: "Org", why: "failed" }] },
      () => {},
    );
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "taskPages.failed",
    );
    expect(screen.queryByText("taskPages.empty")).toBeNull();
    expect(screen.queryByText("0")).toBeNull();
    expect(screen.getByText("taskPages.assignTo")).toBeInTheDocument();
  });
});

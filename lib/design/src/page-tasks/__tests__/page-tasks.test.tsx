import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useRef, useState } from "react";
import { describe, expect, it, vi } from "vitest";

import { detail, person, task } from "../../task-pages/__tests__/records";
import { type TaskPagesEnv, TaskPagesProvider } from "../../task-pages/env";
import type { TaskPort } from "../../task-pages/port";
import { PageTasks } from "../lines";
import { MakeTask } from "../make";
import type { PageTaskPort } from "../port";

const env: TaskPagesEnv = {
  t: (word) => word,
  when: (at) => at.slice(11, 16),
  due: (day) => day,
  language: "en",
  why: (error) => (error as Error).message,
  openLink: vi.fn(),
};

const fake = (over: Partial<PageTaskPort> = {}): PageTaskPort => ({
  ofPage: vi.fn(async () => [task()]),
  get: vi.fn(async () =>
    detail({
      text: "Fix the sheet",
      comments: [
        { id: "1", by: person("Roa", true), at: "", body: "Older" },
        { id: "2", by: person("Roa", true), at: "", body: "Newest" },
      ],
    }),
  ),
  people: vi.fn(async () => [person("Roa", true)]),
  create: vi.fn(async () => []),
  comment: vi.fn(async () => {}),
  share: vi.fn(async () => {}),
  ...over,
});

const draw = (node: React.ReactNode) =>
  render(<TaskPagesProvider env={env}>{node}</TaskPagesProvider>);

const button = (name: string | RegExp) => screen.findByRole("button", { name });

describe("PageTasks", () => {
  it("draws nothing where no task links the page", async () => {
    const port = fake({ ofPage: vi.fn(async () => []) });
    const { container } = draw(
      <PageTasks port={port} page="p" openTask={() => {}} />,
    );
    await waitFor(() => expect(port.ofPage).toHaveBeenCalledWith("p"));
    expect(container).toBeEmptyDOMElement();
  });

  it("opens a task beside its line and closes it by Escape", async () => {
    const port = fake();
    const openTask = vi.fn();
    draw(<PageTasks port={port} page="p" openTask={openTask} />);
    const line = await button(/Title/);
    await userEvent.click(line);
    expect(await screen.findByText("Newest")).toBeInTheDocument();
    expect(screen.queryByText("Older")).toBeNull();
    await userEvent.type(
      screen.getByRole("textbox", { name: "taskPages.comment" }),
      "Thanks{Enter}",
    );
    expect(port.comment).toHaveBeenCalledWith(
      expect.objectContaining({ id: "t" }),
      "Thanks",
    );
    await userEvent.click(await button("taskPages.openTask"));
    expect(openTask).toHaveBeenCalledWith("t");
    await userEvent.keyboard("{Escape}");
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(line).toHaveFocus();
  });
});

function Make({
  port,
  made,
}: {
  port: PageTaskPort;
  made: (task: string) => void;
}) {
  const at = useRef<HTMLButtonElement>(null);
  const [open, setOpen] = useState(false);
  return (
    <>
      <button ref={at} type="button" onClick={() => setOpen(true)}>
        line
      </button>
      <MakeTask
        port={port}
        page={{ link: "grn:page", title: "Plan" }}
        at={at}
        open={open}
        close={() => setOpen(false)}
        made={made}
      />
    </>
  );
}

describe("MakeTask", () => {
  it("makes a task that links the page", async () => {
    const create = vi.fn<TaskPort["create"]>(async () => []);
    const made = vi.fn();
    draw(<Make port={fake({ create })} made={made} />);
    await userEvent.click(await button("line"));
    await userEvent.type(
      screen.getByRole("textbox", { name: "taskPages.draft.title" }),
      "Check{Enter}",
    );
    expect(create.mock.calls[0][0]).toMatchObject({
      title: "Check",
      assignee: "Roa",
      links: ["grn:page"],
    });
    await waitFor(() => expect(made).toHaveBeenCalled());
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("keeps what was written while closed, not once given up", async () => {
    draw(<Make port={fake()} made={() => {}} />);
    const title = () =>
      screen.getByRole("textbox", { name: "taskPages.draft.title" });
    await userEvent.click(await button("line"));
    await userEvent.type(title(), "Half");
    await userEvent.keyboard("{Escape}");
    await userEvent.click(await button("line"));
    expect(title()).toHaveValue("Half");
    await userEvent.click(await button("taskPages.cancel"));
    await userEvent.click(await button("line"));
    expect(title()).toHaveValue("");
  });
});

import { act, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";

import { task } from "../../task-pages/__tests__/records";
import { type TaskPagesEnv, TaskPagesProvider } from "../../task-pages/env";
import { PageTasks } from "../lines";
import type { PageTaskPort } from "../port";
import { useShare } from "../../task-pages/share";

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
  byIds: vi.fn(async () => [task()]),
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

  it("opens a task's screen from its line", async () => {
    const openTask = vi.fn();
    draw(<PageTasks port={fake()} page="p" openTask={openTask} />);
    await userEvent.click(await button(/Title/));
    expect(openTask).toHaveBeenCalledWith("t");
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("is read again when the core says tasks may have changed", async () => {
    let changed = () => {};
    const ofPage = vi.fn(async () => [task()]);
    const port = fake({
      ofPage,
      subscribe: (tell) => {
        changed = tell;
        return () => {};
      },
    });
    draw(<PageTasks port={port} page="p" openTask={() => {}} />);
    await button(/Title/);
    ofPage.mockResolvedValue([task({ title: "Renamed" })]);
    act(() => changed());
    expect(await button(/Renamed/)).toBeVisible();
  });
});

describe("useShare beside a page's lines", () => {
  function Given({ port }: { port: PageTaskPort }) {
    const { ask, question } = useShare(async () => {});
    return (
      <>
        <button
          onClick={() =>
            ask(task().id, [{ link: "grn:page", title: "Plan", to: "Roa" }])
          }
        >
          give
        </button>
        <PageTasks port={port} page="p" openTask={() => {}} />
        {question}
      </>
    );
  }

  it("stands under the line of the task given", async () => {
    draw(<Given port={fake()} />);
    const line = await button(/Title/);
    await userEvent.click(screen.getByRole("button", { name: "give" }));
    await screen.findByRole("dialog", { name: "taskPages.share.title" });
    expect(line).toHaveAttribute("data-asked");
    await userEvent.keyboard("{Escape}");
    await waitFor(() => expect(line).toHaveFocus());
  });

  it("waits for a line that is read after the task is given", async () => {
    let read = () => {};
    const port = fake({
      ofPage: vi.fn(
        () =>
          new Promise<ReturnType<typeof task>[]>((done) => {
            read = () => done([task()]);
          }),
      ),
    });
    draw(<Given port={port} />);
    await userEvent.click(screen.getByRole("button", { name: "give" }));
    expect(screen.queryByRole("dialog")).toBeNull();
    read();
    await screen.findByRole("dialog");
    expect(await button(/Title/)).toHaveAttribute("data-asked");
  });
});

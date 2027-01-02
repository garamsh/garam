import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { describe, expect, it, vi } from "vitest";

import { Blocks } from "../../cowork/blocks/blocks";
import { fromMarkdown } from "../../cowork/editor/markdown";
import type { CoworkEnv } from "../../cowork/env/env";
import type { Block } from "../../cowork/port/model";
import { TaskPagesProvider } from "../../task-pages/env";
import { task } from "../../task-pages/__tests__/records";
import { makePage, mount } from "../../testing/cowork";
import { pageTasks } from "../../testing/page-tasks";
import type { PageLine, PageTaskPort } from "../port";

const screens = {
  t: (word: string) => word,
  when: (at: string) => at,
  due: (day: string) => day,
  language: "en" as const,
  why: (error: unknown) => (error as Error).message,
  openLink: vi.fn(),
};
const bot = { id: "bot", name: "Jin", bot: true };
const person = { id: "sam", name: "Sam", bot: false };
const theirs: PageLine = {
  id: "theirs",
  title: "Fix the retry",
  stage: "doing",
  assignee: bot,
};

function Body({ markdown }: { markdown: string }) {
  const [blocks, set] = useState<Block[]>(() => fromMarkdown(markdown, "me"));
  return (
    <Blocks
      page={makePage("pg", { blocks })}
      readOnly={false}
      titleOf={() => undefined}
      actions={{
        go: vi.fn(),
        setBlocks: set,
        setView: vi.fn(),
        createPage: vi.fn(async () => "page"),
        pickPage: vi.fn() as never,
        focusTitle: vi.fn(),
      }}
      botActions={{
        bots: [],
        ask: vi.fn(),
        takeBack: vi.fn(),
        taskStart: () => undefined,
      }}
    />
  );
}

const show = (markdown: string, port: Partial<PageTaskPort>) => {
  const env = pageTasks([task({ id: "mine", title: "Write the notice" })]);
  Object.assign(env.port, port);
  mount(
    <TaskPagesProvider env={screens}>
      <Body markdown={markdown} />
    </TaskPagesProvider>,
    { pageTasks: env } as Partial<CoworkEnv>,
  );
  return env;
};

const give = () =>
  screen.queryByRole("button", { name: "taskPages.line.give" });

describe("a line given as a task", () => {
  it("is given to those picked, the first of them responsible", async () => {
    const assign = vi.fn(async () => "mine");
    show("- [ ] Write the notice", {
      lines: async () => [],
      holders: async () => [person, bot],
      assign,
    });

    await userEvent.click(
      await screen.findByRole("button", { name: "taskPages.line.give" }),
    );
    await userEvent.click(await screen.findByRole("option", { name: /Jin/ }));
    await userEvent.click(screen.getByRole("option", { name: /Sam/ }));
    expect(screen.getByRole("option", { name: /Jin/ }).textContent).toContain(
      "taskPages.responsible",
    );
    // The trigger has the same name; the popover's button is the last.
    await userEvent.click(
      screen.getAllByRole("button", { name: "taskPages.line.give" }).at(-1)!,
    );

    expect(assign).toHaveBeenCalledWith({
      page: expect.objectContaining({ id: "pg" }),
      title: "Write the notice",
      holders: ["bot", "sam"],
    });
    expect(
      await screen.findByRole("button", { name: /Write the notice/ }),
    ).toHaveProperty("dataset.taskLine", "true");
  });

  it("stays a line of words where the server keeps no lines", async () => {
    const holders = vi.fn(async () => [bot]);
    const lines = vi.fn(async () => {
      throw new Error("none");
    });
    show("- [ ] Write the notice", {
      lines,
      holders,
      assign: vi.fn(async () => "mine"),
    });

    await waitFor(() => expect(lines).toHaveBeenCalled());
    expect(give()).toBeNull();
  });

  it("says why it opens nothing to one who is not in the task", async () => {
    const env = show("[](task:theirs)", {
      lines: async () => [theirs],
    });

    const line = await screen.findByRole("button", { name: /Fix the retry/ });
    await userEvent.click(line);

    expect(env.open).not.toHaveBeenCalled();
    expect(screen.getByRole("status").textContent).toBe("taskPages.line.only");
  });
});

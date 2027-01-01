import { act, fireEvent, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { makePage, mount } from "../../../testing/cowork";
import { pageTasks } from "../../../testing/page-tasks";
import { task } from "../../../task-pages/__tests__/records";
import { TaskPagesProvider } from "../../../task-pages/env";
import { CommentLinkProvider, type FromComment } from "../../comments/context";
import { fromMarkdown, toMarkdown } from "../../editor/markdown";
import type { CoworkEnv } from "../../env/env";
import type { Block } from "../../port/model";
import { Blocks } from "../blocks";

const titles: Record<string, string> = { plain: "A plain page" };
const setBlocks = vi.fn<(blocks: Block[]) => void>();
const createPage = vi.fn(async () => "page");
const go = vi.fn();
const pickPage = vi.fn<(done: (picked: string) => void) => void>();
const screens = {
  t: (word: string) => word,
  when: (at: string) => at,
  due: (day: string) => day,
  language: "en" as const,
  why: (error: unknown) => (error as Error).message,
  openLink: vi.fn(),
};
// What the last write handed to the port would be in the body.
const body = () =>
  toMarkdown(setBlocks.mock.lastCall![0], (id) => titles[id] ?? "old title");

function Body({
  markdown,
  readOnly = false,
  id = "pg",
}: {
  markdown: string;
  readOnly?: boolean;
  id?: string;
}) {
  const [blocks, set] = useState(() => fromMarkdown(markdown, "me"));
  return (
    <Blocks
      page={makePage(id, { blocks })}
      readOnly={readOnly}
      titleOf={(ref) => titles[ref]}
      actions={{
        go,
        setBlocks: (next) => {
          setBlocks(next);
          set(next);
        },
        setView: vi.fn(),
        createPage,
        pickPage: pickPage as never,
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
const show = (
  markdown: string,
  tasks: ReturnType<typeof pageTasks> | undefined,
  over: {
    readOnly?: boolean;
    comment?: (begin: (from: FromComment) => void) => void;
  } = {},
) => {
  const body = <Body markdown={markdown} readOnly={over.readOnly} />;
  return mount(
    <TaskPagesProvider env={screens}>
      {over.comment ? (
        <CommentLinkProvider
          value={{
            takeTasks: (begin) => {
              if (begin) over.comment!(begin);
            },
          }}
        >
          {body}
        </CommentLinkProvider>
      ) : (
        body
      )}
    </TaskPagesProvider>,
    { pageTasks: tasks } as Partial<CoworkEnv>,
  );
};

const line = (name: RegExp | string) => screen.findByRole("button", { name });
const button = (name: string | RegExp) => screen.getByRole("button", { name });
const select = (el: HTMLElement, from: number, to: number) => {
  const range = document.createRange();
  range.setStart(el.firstChild!, from);
  range.setEnd(el.firstChild!, to);
  getSelection()!.removeAllRanges();
  getSelection()!.addRange(range);
  act(() => {
    document.dispatchEvent(new Event("selectionchange"));
  });
};
// Types a command in a line, which opens the menu.
const type = (el: HTMLElement, text: string) => {
  for (const typed of ["/", text]) {
    el.textContent = typed;
    const range = document.createRange();
    range.setStart(el.firstChild!, typed.length);
    getSelection()!.removeAllRanges();
    getSelection()!.addRange(range);
    fireEvent.input(el);
  }
};
const lines = () => screen.getAllByRole("textbox", { name: "block.p" });
// The task the window the page opened made.
const made = (tasks: ReturnType<typeof pageTasks>, id: string) =>
  act(() => tasks.make.mock.lastCall![1](id));

beforeEach(() => {
  vi.clearAllMocks();
  // jsdom lays nothing out, so a range has no box of its own.
  Range.prototype.getClientRects = () =>
    [] as unknown as ReturnType<Range["getClientRects"]>;
  Range.prototype.getBoundingClientRect = () => new DOMRect(0, 0, 0, 0);
});

describe("a task's line in a body", () => {
  it("shows what the core answers of the task, and opens its screen", async () => {
    const tasks = pageTasks([task({ id: "t1", title: "Send it" })]);
    show("[](task:t1)", tasks);
    const at = await line(/Send it/);
    expect(at).toHaveTextContent("taskPages.stage.doing");
    expect(at).toHaveTextContent("Sam");
    await userEvent.click(at);
    expect(tasks.open).toHaveBeenCalledWith("t1");
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("says only that a task it is not answered cannot be read", async () => {
    show("[](task:secret)", pageTasks([]));
    expect(await screen.findByText("taskPages.unreadableTask")).toBeVisible();
    expect(document.body).not.toHaveTextContent("secret");
  });

  it("says why where the tasks could not be read", async () => {
    const tasks = pageTasks();
    tasks.port.byIds.mockRejectedValue(new Error("offline"));
    show("[](task:t1)", tasks);
    expect(await screen.findByText("offline")).toBeVisible();
    expect(screen.queryByText("taskPages.unreadableTask")).toBeNull();
  });

  it("draws nothing in an app without tasks, and stays in the body", () => {
    show("words\n[](task:t1)\n[](question:q)", undefined);
    expect(document.querySelectorAll("[data-block]")).toHaveLength(1);
    const words = screen.getByText("words");
    words.textContent = "words more";
    fireEvent.input(words);
    expect(body()).toBe("words more\n[](task:t1)\n[](question:q)");
  });

  it("draws no line for a question of an older body, and keeps it", async () => {
    show("words\n[](question:q)", pageTasks());
    expect(document.querySelectorAll("[data-block]")).toHaveLength(1);
  });
});

describe("a task made from a page", () => {
  it("is begun empty from the menu and takes the command's line", async () => {
    const tasks = pageTasks([task({ id: "t1" })]);
    show("first\n", tasks);
    type(lines()[1], "/task");
    fireEvent.click(screen.getByRole("option", { name: /task\.new/ }));
    expect(tasks.make.mock.lastCall![0]).toEqual({
      title: "",
      text: "",
      origin: "page/pg",
    });
    await made(tasks, "t1");
    expect(body()).toBe("first\n[](task:t1)");
    expect(await line(/Title/)).toHaveFocus();
  });

  it("is begun from chosen words, which stay in their line", async () => {
    const tasks = pageTasks([task({ id: "t1" })]);
    show("Send the sheet today", tasks);
    select(lines()[0], 0, 14);
    await userEvent.click(button("task.make"));
    expect(tasks.make.mock.lastCall![0]).toEqual({
      title: "Send the sheet",
      text: "Send the sheet",
      origin: "page/pg",
    });
    await made(tasks, "t1");
    expect(body()).toBe("Send the sheet today\n[](task:t1)");
  });

  it("is begun from a comment, named by its first line", async () => {
    const tasks = pageTasks([task({ id: "t1" })]);
    let begin = (_: FromComment) => {};
    show("first\nsecond", tasks, { comment: (take) => (begin = take) });
    act(() => begin({ text: "Check\nthe sum", origin: "comment/pg/c1" }));
    expect(tasks.make.mock.lastCall![0]).toEqual({
      title: "Check",
      text: "Check\nthe sum",
      origin: "comment/pg/c1",
    });
    await made(tasks, "t1");
    expect(body()).toBe("first\nsecond\n[](task:t1)");
  });

  it("writes no line once the page is left", async () => {
    const tasks = pageTasks();
    const drawn = show("first\n", tasks);
    type(lines()[1], "/task");
    fireEvent.click(screen.getByRole("option", { name: /task\.new/ }));
    drawn.unmount();
    setBlocks.mockClear();
    await made(tasks, "t1");
    expect(setBlocks).not.toHaveBeenCalled();
  });
});

describe("a command pressed while its last character is composed", () => {
  it("leaves none of it in the line, and its menu shut", () => {
    const tasks = pageTasks();
    show("first\n", tasks);
    const el = lines()[1];
    el.focus();
    type(el, "/태스");
    fireEvent.compositionStart(el);
    type(el, "/태스크");
    fireEvent.click(screen.getByRole("option", { name: /task\.new/ }));
    expect(tasks.make).toHaveBeenCalledTimes(1);
    expect(el).toHaveTextContent("");
    expect(body()).toBe("first\n");
    expect(screen.queryByRole("option")).toBeNull();
  });
});

describe("a page line the app holds nothing of", () => {
  it("is shut where the reader may not read the page", async () => {
    const tasks = pageTasks();
    tasks.getPage.mockRejectedValue(
      Object.assign(new Error("no"), { status: 404 }),
    );
    show("[Secret](node:t2)\n[](node:plain)", tasks);
    expect(await screen.findByText("task.shut")).toBeVisible();
    expect(screen.queryByText(/Secret/)).toBeNull();
    expect(button("A plain page")).toBeVisible();
  });

  it("is a page like any other where the app only does not know it", async () => {
    const tasks = pageTasks();
    let answer = () => {};
    tasks.getPage.mockImplementation(async (id) => {
      if (id === "down") throw new TypeError("offline");
      await new Promise<void>((done) => (answer = done));
      return makePage(id, { title: "Under another" });
    });
    show("[](node:down)\n[](node:under)", tasks);
    await waitFor(() => expect(tasks.getPage).toHaveBeenCalledTimes(2));
    expect(screen.queryByText("task.shut")).toBeNull();
    await userEvent.click(
      screen.getAllByRole("button", { name: "untitled" })[0],
    );
    expect(go).toHaveBeenLastCalledWith("down");
    await act(async () => answer());
    await userEvent.click(button("Under another"));
    expect(go).toHaveBeenLastCalledWith("under");
  });

  it("is asked for again, where it was not read, as the person comes back", async () => {
    const tasks = pageTasks();
    tasks.getPage.mockRejectedValueOnce(
      Object.assign(new Error("offline"), { status: 0 }),
    );
    show("[](node:under)", tasks);
    await waitFor(() => expect(tasks.getPage).toHaveBeenCalledTimes(1));
    await act(async () => {});
    fireEvent.focus(window);
    expect(await line(/^under$/)).toBeVisible();
    fireEvent.focus(window);
    await act(async () => {});
    expect(tasks.getPage).toHaveBeenCalledTimes(2);
  });

  it("is written with its title where it is picked for a line", async () => {
    pickPage.mockImplementation((done) => done("plain"));
    show("first\n", pageTasks());
    type(lines()[1], "/mention");
    fireEvent.click(screen.getByRole("option", { name: /block\.link/ }));
    await act(async () => {});
    expect(body()).toBe("first\n[A plain page](node:plain)");
  });
});

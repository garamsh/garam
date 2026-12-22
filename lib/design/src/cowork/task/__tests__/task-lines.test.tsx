import {
  act,
  fireEvent,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { expectTouchSized, makePage, mount } from "../../../testing/cowork";
import {
  makeQuestion,
  makeTask,
  me,
  taskEnv,
} from "../../../testing/cowork-tasks";
import { Blocks } from "../../blocks/blocks";
import type { CoworkEnv } from "../../env/env";
import { fromMarkdown, toMarkdown } from "../../editor/markdown";
import type { Block, TaskDraft } from "../../port/model";

const titles: Record<string, string> = { plain: "A plain page" };
const setBlocks = vi.fn<(blocks: Block[]) => void>();
const createPage = vi.fn(async () => "page");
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
        go: vi.fn(),
        setBlocks: (next) => {
          setBlocks(next);
          set(next);
        },
        setView: vi.fn(),
        createPage,
        pickPage: vi.fn(),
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
  tasks: ReturnType<typeof taskEnv> | undefined,
  over: { readOnly?: boolean; env?: Partial<CoworkEnv>; id?: string } = {},
) =>
  mount(<Body markdown={markdown} readOnly={over.readOnly} id={over.id} />, {
    tasks,
    ...over.env,
  });

const line = (name: RegExp) => screen.findByRole("button", { name });
const shown = () => screen.queryByRole("dialog");
const field = (name: string) => screen.getByRole("textbox", { name });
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
// Types a command in a line and picks what the menu then has first.
const command = (el: HTMLElement, text: string) => {
  for (const typed of ["/", text]) {
    el.textContent = typed;
    const range = document.createRange();
    range.setStart(el.firstChild!, typed.length);
    getSelection()!.removeAllRanges();
    getSelection()!.addRange(range);
    fireEvent.input(el);
  }
  fireEvent.click(screen.getByRole("option", { name: /task\.new/ }));
};

beforeEach(() => {
  vi.clearAllMocks();
  // jsdom lays nothing out, so a range has no box of its own.
  Range.prototype.getClientRects = () =>
    [] as unknown as ReturnType<Range["getClientRects"]>;
  Range.prototype.getBoundingClientRect = () => new DOMRect(0, 0, 0, 0);
});

describe("a task's line in a body", () => {
  it("shows the title, the state and the assignee the port answers", async () => {
    show("[](node:t1)", taskEnv({ tasks: [makeTask("t1")] }));
    expect(await line(/Task t1/)).toHaveTextContent("Task t1stage.doing");
    expect(await line(/Task t1/)).toHaveTextContent("Loa");
  });

  it("tells nothing of a task the port leaves out, and leaves a page a page", async () => {
    show("[Secret](node:t2)\n[](node:plain)", taskEnv());
    expect(await screen.findByText("task.shut")).toBeVisible();
    expect(screen.queryByText(/Secret/)).toBeNull();
    expect(screen.queryByText(/stage\./)).toBeNull();
    expect(button("A plain page")).toBeVisible();
  });

  it("claims nothing of a line while the tasks could not be read", async () => {
    const tasks = taskEnv();
    tasks.port.listPageTasks.mockRejectedValue(new TypeError("offline"));
    show("[](node:t2)", tasks);
    expect(await screen.findByText("task.unread")).toBeVisible();
    expect(screen.queryByText("task.shut")).toBeNull();
  });

  it("stays the page line it was in an app without tasks", () => {
    show("[](node:plain)\n[](question:q)", undefined);
    expect(button("A plain page")).toBeVisible();
  });

  it("reads nothing where the body names no page", async () => {
    const tasks = taskEnv();
    show("words", tasks);
    await act(() => new Promise((done) => setTimeout(done, 10)));
    expect(tasks.port.listPageTasks).not.toHaveBeenCalled();
  });

  it("is written without its title the next time the body is", async () => {
    show(
      "words\n[Old name](node:t1)\n[A page](node:plain)",
      taskEnv({ tasks: [makeTask("t1")] }),
    );
    await line(/Task t1/);
    const words = screen.getByText("words");
    words.textContent = "words more";
    fireEvent.input(words);
    expect(body()).toBe("words more\n[](node:t1)\n[A page](node:plain)");
  });
});

describe("a question's line in a body", () => {
  it("is drawn from its record, answered there, and one of another page is not", async () => {
    const tasks = taskEnv({ questions: [makeQuestion("q1")] });
    show("[](question:q1)\n[](question:elsewhere)", tasks, { readOnly: true });
    await userEvent.click(await line(/Ship/));
    expect(tasks.port.answerQuestion).toHaveBeenCalledWith("pg", "q1", {
      button: 0,
    });
    expect(screen.getAllByText("Ship it now?")).toHaveLength(1);
    expect(document.body).not.toHaveTextContent("elsewhere");
  });

  it("is kept as it was written where it draws nothing", async () => {
    show("words\n[](question:gone)", taskEnv());
    const words = screen.getByText("words");
    words.textContent = "more";
    fireEvent.input(words);
    expect(body()).toBe("more\n[](question:gone)");
  });
});

describe("a task's window", () => {
  it("shows the task, how its page begins and its question, from the keyboard alone", async () => {
    const tasks = taskEnv({
      tasks: [makeTask("t1", { stage: "yours", assignee: me })],
      questions: [makeQuestion("q2")],
    });
    show("[](node:t1)", tasks, { readOnly: true });
    (await line(/Task t1/)).focus();
    await userEvent.keyboard("{Enter}");
    const box = within(await screen.findByRole("dialog", { name: "Task t1" }));
    expect(await box.findByText("How it begins")).toBeVisible();
    expect(box.getByText("stage.yours")).toBeVisible();
    // Whoever asks is the one named beside it.
    expect(box.getByText("Loa")).toBeVisible();
    await userEvent.tab();
    expect(box.getByRole("button", { name: "Ship" })).toHaveFocus();
    await userEvent.tab();
    await userEvent.keyboard("{Enter}");
    expect(tasks.port.answerQuestion).toHaveBeenCalledWith("t1", "q2", {
      button: 1,
    });
    await userEvent.keyboard("{Escape}");
    expect(shown()).toBeNull();
    await waitFor(() => expect(button(/Task t1/)).toHaveFocus());
  });

  it("opens the task as a page", async () => {
    const tasks = taskEnv({ tasks: [makeTask("t1")] });
    show("[](node:t1)", tasks);
    await userEvent.click(await line(/Task t1/));
    await userEvent.click(button("task.openPage"));
    expect(tasks.port.openTask).toHaveBeenCalledWith("t1");
  });

  it("closes where its line is pressed again", async () => {
    show("[](node:t1)", taskEnv({ tasks: [makeTask("t1")] }));
    await userEvent.click(await line(/Task t1/));
    expect(shown()).toBeVisible();
    await userEvent.click(button(/^Task t1/));
    expect(shown()).toBeNull();
  });

  it("keeps the reply being written over a press outside and Escape, and with the app", async () => {
    const tasks = taskEnv({
      tasks: [makeTask("t1")],
      questions: [makeQuestion("q3")],
    });
    show("[](node:t1)\nwords", tasks);
    const typed = async () =>
      screen.findByRole("textbox", { name: "question.otherwise" });
    await userEvent.click(await line(/Task t1/));
    await userEvent.type(await typed(), "not");
    await userEvent.click(screen.getByText("words"));
    expect(shown()).toBeNull();
    await userEvent.click(button(/Task t1/));
    expect(await typed()).toHaveValue("not");
    await userEvent.type(await typed(), " yet");
    await userEvent.keyboard("{Escape}");
    expect(shown()).toBeNull();
    await userEvent.click(button(/Task t1/));
    expect(await typed()).toHaveValue("not yet");
    expect(tasks.port.keepReply).toHaveBeenLastCalledWith(
      "me team answer/q3",
      "not yet",
    );
  });

  it("says a task that was taken from the person is not theirs to open", async () => {
    const tasks = taskEnv({ tasks: [makeTask("t1", { title: "Hidden" })] });
    tasks.port.getTask.mockRejectedValue(
      Object.assign(new Error("no"), { status: 403 }),
    );
    show("[](node:t1)", tasks);
    await userEvent.click(await line(/Hidden/));
    expect(await within(shown()!).findByRole("alert")).toHaveTextContent(
      "task.shut",
    );
    expect(shown()).not.toHaveTextContent("Hidden");
  });
});

describe("a new task", () => {
  const drafted = async (tasks: ReturnType<typeof taskEnv>, id?: string) => {
    show("first\n\nlast", tasks, { id });
    command(screen.getAllByRole("textbox", { name: "block.p" })[1], "/task");
    await screen.findByRole("dialog", { name: "task.new" });
  };

  it("begins from the menu as a draft for its maker, which the body holds no line of", async () => {
    const tasks = taskEnv();
    await drafted(tasks);
    expect(field("task.title")).toHaveFocus();
    await userEvent.type(field("task.title"), "Deploy");
    expect(button(/Deploy.*task\.writing/)).toBeVisible();
    expect(button(/task\.assignee.*Me/)).toBeVisible();
    // The words of the command are gone and nothing took their place.
    expect(body()).toBe("first\n\nlast");
    expect(createPage).not.toHaveBeenCalled();
    const { keepTaskDraft, readTaskDrafts, ...others } = tasks.port;
    expect(readTaskDrafts).toHaveBeenCalledWith("pg");
    expect(keepTaskDraft).toHaveBeenLastCalledWith(
      expect.objectContaining({ title: "Deploy", page: "pg", assignee: "me" }),
    );
    for (const [name, call] of Object.entries(others))
      expect(call, name).not.toHaveBeenCalled();
  });

  it("begins from chosen words, which are its title and stay in their line", async () => {
    show("Ask for the key today", taskEnv());
    select(screen.getByText("Ask for the key today"), 0, 15);
    await userEvent.click(button("task.make"));
    expect(field("task.title")).toHaveValue("Ask for the key");
    expect(screen.getByText("Ask for the key today")).toBeVisible();
    expect(setBlocks).not.toHaveBeenCalled();
  });

  it("is kept over a press outside and Escape, and is opened again from its line", async () => {
    await drafted(taskEnv());
    await userEvent.type(field("task.title"), "Deploy");
    await userEvent.keyboard("{Escape}");
    expect(shown()).toBeNull();
    await userEvent.click(button(/Deploy/));
    await userEvent.type(field("task.text"), "Ship it?");
    await userEvent.click(screen.getByText("first"));
    expect(shown()).toBeNull();
    await userEvent.click(button(/Deploy/));
    expect(field("task.title")).toHaveValue("Deploy");
    expect(field("task.text")).toHaveValue("Ship it?");
  });

  it("is made where it is sent, and its line takes the draft's place and the focus", async () => {
    const tasks = taskEnv();
    await drafted(tasks);
    await userEvent.type(field("task.title"), "Deploy");
    await userEvent.click(button(/task\.assignee/));
    await userEvent.click(screen.getByRole("menuitem", { name: /Loa/ }));
    await userEvent.type(field("task.text"), "Ship it?");
    await userEvent.click(button("task.addButton"));
    await userEvent.type(field("task.button 1"), "Yes");
    await userEvent.click(
      screen.getByRole("combobox", { name: "task.buttonKind 1" }),
    );
    await userEvent.click(
      screen.getByRole("option", { name: "button.primary" }),
    );
    await userEvent.click(button("task.send"));
    expect(tasks.port.createTask).toHaveBeenCalledTimes(1);
    expect(tasks.port.createTask).toHaveBeenCalledWith({
      title: "Deploy",
      assignee: "loa",
      parent: "pg",
      ask: { text: "Ship it?", buttons: [{ label: "Yes", kind: "primary" }] },
    });
    await waitFor(() => expect(body()).toBe("first\n[](node:made)\nlast"));
    expect(shown()).toBeNull();
    expect(screen.queryByText("task.writing")).toBeNull();
    expect(button(/Deploy.*stage\.delivered/)).toHaveFocus();
    await waitFor(() => expect(tasks.port.dropTaskDraft).toHaveBeenCalled());
  });

  it("stays a draft where it was refused, and says so", async () => {
    const tasks = taskEnv();
    tasks.port.createTask.mockRejectedValue(
      Object.assign(new Error("no"), { status: 403 }),
    );
    await drafted(tasks);
    await userEvent.type(field("task.title"), "Deploy");
    await userEvent.click(button("task.send"));
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "task.failed.denied",
    );
    expect(field("task.title")).toHaveValue("Deploy");
    expect(body()).toBe("first\n\nlast");
  });

  it("is not sent past its limits, and says why", async () => {
    const tasks = taskEnv();
    await drafted(tasks);
    await userEvent.type(field("task.title"), "Deploy");
    await userEvent.type(field("task.text"), "Which?");
    await userEvent.click(button("task.addButton"));
    await userEvent.click(button("task.send"));
    expect(screen.getByRole("alert")).toHaveTextContent("problem.askSelf");
    await userEvent.click(button(/task\.assignee/));
    await userEvent.click(screen.getByRole("menuitem", { name: /Loa/ }));
    expect(screen.getByRole("alert")).toHaveTextContent("problem.labelEmpty");
    await userEvent.type(field("task.button 1"), "A");
    await userEvent.click(button("task.addButton"));
    await userEvent.type(field("task.button 2"), "A");
    expect(screen.getByRole("alert")).toHaveTextContent("problem.labelTwice");
    await userEvent.click(button("task.send"));
    expect(tasks.port.createTask).not.toHaveBeenCalled();
    for (let n = 3; n <= 6; n++)
      await userEvent.click(button("task.addButton"));
    expect(screen.queryByRole("button", { name: "task.addButton" })).toBeNull();
    expect(screen.getByText("task.problem.buttonsMany")).toBeVisible();
    await userEvent.click(button("task.removeButton 6"));
    expect(button("task.addButton")).toBeVisible();
    expectTouchSized(shown()!);
  });

  it("is thrown away with its line", async () => {
    const tasks = taskEnv();
    await drafted(tasks);
    await userEvent.click(button("task.discard"));
    expect(shown()).toBeNull();
    expect(screen.queryByText("task.writing")).toBeNull();
    await waitFor(() => expect(tasks.port.dropTaskDraft).toHaveBeenCalled());
  });

  it("is there again after the app was closed, after the line that says the same", async () => {
    const draft: TaskDraft = {
      id: "kept",
      writer: "me team",
      page: "pg",
      after: { id: "an ID of before", text: "first" },
      title: "Kept",
      assignee: "me",
      text: "",
      buttons: [],
    };
    show("first\nlast", taskEnv({ drafts: [draft] }));
    const at = await line(/Kept/);
    const { DOCUMENT_POSITION_FOLLOWING: FOLLOWS } = Node;
    const after = (a: HTMLElement, b: HTMLElement) =>
      !!(a.compareDocumentPosition(b) & FOLLOWS);
    expect(after(screen.getByText("first"), at)).toBe(true);
    expect(after(at, screen.getByText("last"))).toBe(true);
  });

  it("is put in the body when the page is next open where it was left while it was sent", async () => {
    let answer = () => {};
    const tasks = taskEnv();
    tasks.port.createTask.mockImplementation(
      () => new Promise((done) => (answer = () => done(makeTask("made")))),
    );
    const { unmount } = show("first", tasks);
    select(screen.getByText("first"), 0, 5);
    await userEvent.click(button("task.make"));
    await userEvent.click(button("task.send"));
    setBlocks.mockClear();
    unmount();
    await act(async () => answer());
    expect(setBlocks).not.toHaveBeenCalled();
    const kept = await waitFor(() => {
      const last = tasks.port.keepTaskDraft.mock.lastCall as unknown as [
        TaskDraft,
      ];
      expect(last[0].sent).toBe("made");
      return last[0];
    });
    const again = taskEnv({ drafts: [kept], tasks: [makeTask("made")] });
    show("first", again);
    await waitFor(() => expect(body()).toBe("first\n[](node:made)"));
    await waitFor(() =>
      expect(again.port.dropTaskDraft).toHaveBeenCalledWith(kept.id),
    );
    expect(setBlocks).toHaveBeenCalledTimes(1);
  });

  it("is shown to nobody else who signs in here", async () => {
    const draft: TaskDraft = {
      id: "theirs",
      writer: "me team",
      page: "pg",
      after: { id: "a", text: "first" },
      title: "Secret",
      assignee: "me",
      text: "",
      buttons: [],
    };
    const tasks = taskEnv({
      drafts: [draft, { ...draft, id: "s", sent: "x" }],
    });
    show("first", tasks, {
      env: { signedIn: { person: "other", org: "team" } },
    });
    await waitFor(() => expect(tasks.port.readTaskDrafts).toHaveBeenCalled());
    await act(async () => {});
    expect(screen.queryByText("Secret")).toBeNull();
    expect(setBlocks).not.toHaveBeenCalled();
    expect(tasks.port.dropTaskDraft).not.toHaveBeenCalled();
  });

  it("is not begun while nobody knows who writes", () => {
    show("words", taskEnv(), { env: { signedIn: undefined } });
    select(screen.getByText("words"), 0, 5);
    expect(screen.queryByRole("button", { name: "task.make" })).toBeNull();
  });

  it("is not offered to someone who may only read", () => {
    show("words", taskEnv(), { readOnly: true });
    select(screen.getByText("words"), 0, 5);
    expect(screen.queryByRole("button", { name: "task.make" })).toBeNull();
  });
});

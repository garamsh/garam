import {
  act,
  cleanup,
  fireEvent,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import {
  expectTouchSized,
  layersIn,
  makePage,
  mount,
} from "../../../testing/cowork";
import { commentEnv } from "../../../testing/cowork-comments";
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
const go = vi.fn();
const pickPage = vi.fn<(done: (picked: string) => void) => void>();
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
const command = (el: HTMLElement, text: string) => {
  type(el, text);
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

  it("draws a bot the app does not know with the look garam answered, in the line and its window", async () => {
    const naru = {
      id: "grn:naru",
      name: "Naru",
      bot: true,
      look: { color: "rose", tool: "pencil" },
    };
    const picked = ["body-rose", "tool-pencil"];
    show(
      "[](node:t1)",
      taskEnv({ tasks: [makeTask("t1", { assignee: naru })] }),
    );
    const at = await line(/Task t1/);
    expect(layersIn(at)).toEqual(picked);
    await userEvent.click(at);
    expect(layersIn(shown()!)).toEqual(picked);
  });

  it("names the reader to the word for them, so none shows a blank name", async () => {
    show("[](node:t1)", taskEnv({ tasks: [makeTask("t1", { assignee: me })] }));
    expect(await line(/Task t1/)).toHaveTextContent("task.me Me");
  });

  it("tells nothing of a task the port refuses, and leaves a page a page", async () => {
    const tasks = taskEnv();
    tasks.port.getPage.mockRejectedValue(
      Object.assign(new Error("no"), { status: 403 }),
    );
    show("[Secret](node:t2)\n[](node:plain)", tasks);
    expect(await screen.findByText("task.shut")).toBeVisible();
    expect(screen.queryByText(/Secret/)).toBeNull();
    expect(screen.queryByText(/stage\./)).toBeNull();
    expect(button("A plain page")).toBeVisible();
  });

  it("is a page like any other where the app only does not know it, and opens", async () => {
    const tasks = taskEnv();
    let answer = () => {};
    tasks.port.getPage.mockImplementation(async (id: string) => {
      if (id === "down") throw new TypeError("offline");
      await new Promise<void>((done) => (answer = done));
      return makePage(id, { title: "Under a task" });
    });
    show("[](node:down)\n[](node:under)", tasks);
    await waitFor(() => expect(tasks.port.getPage).toHaveBeenCalledTimes(2));
    expect(screen.queryByText("task.shut")).toBeNull();
    await userEvent.click(
      screen.getAllByRole("button", { name: "untitled" })[0],
    );
    expect(go).toHaveBeenLastCalledWith("down");
    await act(async () => answer());
    await userEvent.click(button("Under a task"));
    expect(go).toHaveBeenLastCalledWith("under");
  });

  it("is asked for again, where it was not read, as the person comes back", async () => {
    const tasks = taskEnv();
    tasks.port.getPage.mockRejectedValueOnce(
      Object.assign(new Error("offline"), { status: 0 }),
    );
    show("[](node:under)", tasks);
    await waitFor(() => expect(tasks.port.getPage).toHaveBeenCalledTimes(1));
    await act(async () => {});
    expect(screen.queryByText("under")).toBeNull();
    fireEvent.focus(window);
    expect(await line(/^under$/)).toBeVisible();
    fireEvent.focus(window);
    await act(async () => {});
    expect(tasks.port.getPage).toHaveBeenCalledTimes(2);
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

describe("a command pressed while its last character is composed", () => {
  it("leaves none of it in the line, and its menu shut", async () => {
    show("first\n", taskEnv());
    const el = screen.getAllByRole("textbox", { name: "block.p" })[1];
    el.focus();
    type(el, "/태스");
    fireEvent.compositionStart(el);
    type(el, "/태스크");
    fireEvent.click(screen.getByRole("option", { name: /task\.new/ }));
    expect(await screen.findByRole("dialog")).toBeVisible();
    expect(el).toHaveTextContent("");
    expect(body()).toBe("first\n");
    expect(screen.queryByRole("option")).toBeNull();
  });
});

describe("a page picked for a line", () => {
  // Opens the menu in the empty line and links the page picked.
  const link = async (tasks: ReturnType<typeof taskEnv>, ref: string) => {
    pickPage.mockImplementation((done) => done(ref));
    show("first\n", tasks);
    const el = screen.getAllByRole("textbox", { name: "block.p" })[1];
    type(el, "/mention");
    fireEvent.click(screen.getByRole("option", { name: /block\.link/ }));
    await act(async () => {});
  };

  it("is written with no title where it is a task", async () => {
    const tasks = taskEnv({ tasks: [makeTask("t1")] });
    await link(tasks, "t1");
    for (const [blocks] of setBlocks.mock.calls)
      expect(toMarkdown(blocks, () => "Task t1")).not.toContain("Task t1");
    expect(body()).toBe("first\n[](node:t1)");
    expect(await line(/Task t1/)).toBeVisible();
  });

  it("is written with its title once it is known to be no task", async () => {
    await link(taskEnv(), "plain");
    expect(body()).toBe("first\n[A plain page](node:plain)");
  });

  it.each([
    new TypeError("offline"),
    Object.assign(new Error("no"), { status: 403 }),
    Object.assign(new Error("none"), { status: 404 }),
    Object.assign(new Error("bad"), { status: 400, code: "invalid" }),
  ])("is written with no title where nobody can say (%s)", async (error) => {
    const tasks = taskEnv();
    tasks.port.getTask.mockRejectedValue(error);
    await link(tasks, "plain");
    expect(body()).toBe("first\n[](node:plain)");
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

  it("takes a reply where the app has comments, and none beside a question to answer", async () => {
    const comments = commentEnv();
    show("[](node:t1)", taskEnv({ tasks: [makeTask("t1")] }), {
      env: { comments },
    });
    await userEvent.click(await line(/Task t1/));
    const box = await screen.findByRole("textbox", { name: "comment.reply" });
    box.textContent = "On it";
    fireEvent.input(box);
    await userEvent.click(button("comment.send"));
    expect(comments.port.addComment).toHaveBeenCalledWith("t1", {
      body: "On it",
    });
    expect(await within(shown()!).findByText("On it")).toBeVisible();
    cleanup();
    const asked = taskEnv({
      tasks: [makeTask("t2")],
      questions: [makeQuestion("q9")],
    });
    show("[](node:t2)", asked, { env: { comments } });
    await userEvent.click(await line(/Task t2/));
    await screen.findByRole("textbox", { name: "question.otherwise" });
    expect(screen.queryByRole("textbox", { name: "comment.reply" })).toBeNull();
  });

  it.each([
    ["may only view its page", async () => "view" as const],
    ["may not open its page", async () => null],
    [
      "is not known to have a role there",
      async () => {
        throw new TypeError("offline");
      },
    ],
  ])("takes no reply from someone who %s", async (_, role) => {
    const comments = commentEnv();
    comments.port.roleOn.mockImplementation(role);
    show("[](node:t1)", taskEnv({ tasks: [makeTask("t1")] }), {
      env: { comments },
    });
    await userEvent.click(await line(/Task t1/));
    await screen.findByText("How it begins");
    await waitFor(() =>
      expect(comments.port.roleOn).toHaveBeenCalledWith("t1"),
    );
    await act(async () => {});
    expect(screen.queryByRole("textbox", { name: "comment.reply" })).toBeNull();
  });

  it("goes back to the conversation it was made from, where that can be read", async () => {
    const comments = commentEnv();
    const made = makeTask("t1", { origin: "comment/plan/c-1" });
    show("[](node:t1)", taskEnv({ tasks: [made] }), { env: { comments } });
    await userEvent.click(await line(/Task t1/));
    await userEvent.click(
      await screen.findByRole("button", { name: "comment.openOrigin" }),
    );
    expect(comments.port.openComment).toHaveBeenCalledWith("plan", "c-1");
    expect(shown()).toBeNull();
    cleanup();
    const shut = taskEnv({ tasks: [made] });
    const read = shut.port.getPage.getMockImplementation()!;
    shut.port.getPage.mockImplementation(async (id) => {
      if (id === "plan") throw Object.assign(new Error("no"), { status: 403 });
      return read(id);
    });
    show("[](node:t1)", shut, { env: { comments } });
    await userEvent.click(await line(/Task t1/));
    await screen.findByText("How it begins");
    await act(async () => {});
    expect(shut.port.getPage).toHaveBeenCalledWith("plan");
    expect(
      screen.queryByRole("button", { name: "comment.openOrigin" }),
    ).toBeNull();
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
    // The page is behind the window, and read by no one while it is open.
    expect(
      screen.getByRole("button", {
        name: /Deploy.*task\.writing/,
        hidden: true,
      }),
    ).toBeInTheDocument();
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
    await userEvent.click(
      document.querySelector('[data-slot="dialog-overlay"]')!,
    );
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

  it("is sent once, also from a window opened again while it is on its way", async () => {
    let answer = () => {};
    const tasks = taskEnv();
    const make = tasks.port.createTask.getMockImplementation()!;
    tasks.port.createTask.mockImplementation(async (draft) => {
      await new Promise<void>((done) => (answer = done));
      return make(draft);
    });
    await drafted(tasks);
    await userEvent.type(field("task.title"), "Deploy");
    await userEvent.click(button("task.send"));
    await userEvent.keyboard("{Escape}");
    await userEvent.click(button(/Deploy/));
    expect(button("task.send")).toBeDisabled();
    expect(button("task.cancel")).toBeDisabled();
    expect(screen.getByText("task.sending")).toBeVisible();
    await act(async () => answer());
    await waitFor(() => expect(body()).toBe("first\n[](node:made)\nlast"));
    expect(tasks.port.createTask).toHaveBeenCalledTimes(1);
  });

  it("is sent once where its page was left and opened again meanwhile", async () => {
    let answer = () => {};
    const tasks = taskEnv();
    const make = tasks.port.createTask.getMockImplementation()!;
    tasks.port.createTask.mockImplementation(async (draft) => {
      await new Promise<void>((done) => (answer = done));
      return make(draft);
    });
    await drafted(tasks);
    await userEvent.type(field("task.title"), "Deploy");
    const kept = tasks.port.keepTaskDraft.mock.lastCall as unknown as [
      TaskDraft,
    ];
    await userEvent.click(button("task.send"));
    cleanup();
    tasks.port.readTaskDrafts.mockResolvedValue([kept[0]]);
    show("first\n\nlast", tasks);
    await userEvent.click(await line(/Deploy/));
    expect(button("task.send")).toBeDisabled();
    await act(async () => answer());
    await waitFor(() => expect(body()).toBe("first\n[](node:made)\nlast"));
    expect(screen.queryByText("task.writing")).toBeNull();
    expect(tasks.port.createTask).toHaveBeenCalledTimes(1);
  });

  it("says it could not be kept or read on this device", async () => {
    const tasks = taskEnv();
    tasks.port.readTaskDrafts.mockRejectedValueOnce(new Error("busy"));
    tasks.port.keepTaskDraft.mockRejectedValue(new Error("full"));
    await drafted(tasks);
    expect(screen.getByText("task.unread")).toBeVisible();
    expect(await screen.findByText("task.unkept")).toBeVisible();
    tasks.port.keepTaskDraft.mockResolvedValue(undefined);
    await userEvent.type(field("task.title"), "D");
    await waitFor(() => expect(screen.queryByText("task.unkept")).toBeNull());
    fireEvent.focus(window);
    await waitFor(() => expect(screen.queryByText("task.unread")).toBeNull());
  });

  it("stays by its empty line where a body read again gives that another ID", async () => {
    const draft: TaskDraft = {
      id: "between",
      writer: "me team",
      page: "pg",
      after: { id: "an ID of before", text: "", at: 1 },
      title: "Between",
      assignee: "me",
      text: "",
      buttons: [],
    };
    const comesBefore = (one: HTMLElement, other: HTMLElement) =>
      !!(one.compareDocumentPosition(other) & Node.DOCUMENT_POSITION_FOLLOWING);
    show(
      "\nfirst\n\nlast",
      taskEnv({ drafts: [{ ...draft, after: { ...draft.after, at: 2 } }] }),
    );
    const at = await line(/Between/);
    expect(comesBefore(screen.getByText("first"), at)).toBe(true);
    expect(comesBefore(at, screen.getByText("last"))).toBe(true);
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

  it("says why it was refused also in a window opened after that", async () => {
    let refuse = () => {};
    const tasks = taskEnv();
    tasks.port.createTask.mockImplementationOnce(
      () =>
        new Promise((_, no) => {
          refuse = () => no(Object.assign(new Error("late"), { status: 0 }));
        }),
    );
    await drafted(tasks);
    await userEvent.type(field("task.title"), "Deploy");
    await userEvent.click(button("task.send"));
    await userEvent.keyboard("{Escape}");
    await act(async () => refuse());
    await userEvent.click(button(/Deploy/));
    expect(screen.getByRole("alert")).toHaveTextContent("task.unsure");
    expect(screen.queryByText("task.sending")).toBeNull();
    await userEvent.click(button("task.send"));
    await waitFor(() => expect(body()).toBe("first\n[](node:made)\nlast"));
  });

  it("is not made twice where the page was left before the answer", async () => {
    const tasks = taskEnv();
    // The answer never comes; the task is made all the same.
    tasks.port.createTask.mockImplementationOnce(() => new Promise(() => {}));
    await drafted(tasks);
    await userEvent.type(field("task.title"), "Deploy");
    await userEvent.click(button("task.send"));
    await waitFor(() => expect(tasks.port.createTask).toHaveBeenCalled());
    const kept = tasks.port.keepTaskDraft.mock.lastCall as unknown as [
      TaskDraft,
    ];
    expect(kept[0].tried).toBeDefined();
    cleanup();
    // As a page loaded anew holds it: nothing is known to be on its way.
    const lost = { ...kept[0], id: `${kept[0].id}-reloaded` };
    const made = makeTask("made", { title: "Deploy", assignee: me });
    made.last.at = Date.now();
    const later = taskEnv({ drafts: [lost], tasks: [made] });
    later.port.listPages.mockResolvedValue([
      makePage("made", { parent: "pg", title: "Deploy" }),
    ]);
    show("first\n\nlast", later);
    await waitFor(() => expect(body()).toBe("first\n[](node:made)\nlast"));
    expect(screen.queryByText("task.writing")).toBeNull();
    expect(later.port.createTask).not.toHaveBeenCalled();
  });

  it("is sent again where no task was made of it", async () => {
    const draft: TaskDraft = {
      id: "unanswered",
      writer: "me team",
      page: "pg",
      after: { id: "gone", text: "", at: 1 },
      title: "Deploy",
      assignee: "me",
      text: "",
      buttons: [],
      tried: Date.now(),
    };
    const tasks = taskEnv({ drafts: [draft] });
    show("first\n\nlast", tasks);
    await userEvent.click(await line(/Deploy/));
    expect(screen.getByRole("alert")).toHaveTextContent("task.unsure");
    expect(tasks.port.createTask).not.toHaveBeenCalled();
    await userEvent.click(button("task.send"));
    await waitFor(() => expect(body()).toBe("first\n[](node:made)\nlast"));
    expect(tasks.port.createTask).toHaveBeenCalledTimes(1);
  });

  it("opens the window of a line pressed before its task is read", async () => {
    let read = () => {};
    const tasks = taskEnv({ tasks: [makeTask("t1")] });
    const list = tasks.port.listPageTasks.getMockImplementation()!;
    tasks.port.listPageTasks.mockImplementation(async () => {
      await new Promise<void>((done) => (read = done));
      return list();
    });
    show("[](node:t1)\n[A plain page](node:plain)", tasks);
    await userEvent.click(button(/task\.untitled|untitled/));
    expect(go).not.toHaveBeenCalled();
    expect(shown()).toBeNull();
    await waitFor(() => expect(tasks.port.listPageTasks).toHaveBeenCalled());
    await act(async () => read());
    expect(await screen.findByRole("dialog")).toBeVisible();
    expect(go).not.toHaveBeenCalled();
  });

  it("goes to a plain page pressed before the tasks are read", async () => {
    let read = () => {};
    const tasks = taskEnv();
    tasks.port.listPageTasks.mockImplementation(async () => {
      await new Promise<void>((done) => (read = done));
      return [];
    });
    show("[A plain page](node:plain)", tasks);
    await userEvent.click(button(/A plain page/));
    expect(go).not.toHaveBeenCalled();
    await waitFor(() => expect(tasks.port.listPageTasks).toHaveBeenCalled());
    await act(async () => read());
    await waitFor(() => expect(go).toHaveBeenCalledWith("plain"));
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
    await userEvent.click(button("task.cancel"));
    expect(shown()).toBeNull();
    expect(screen.queryByText("task.writing")).toBeNull();
    await waitFor(() => expect(tasks.port.dropTaskDraft).toHaveBeenCalled());
  });

  it("is there again after the app was closed, after the line that says the same", async () => {
    const draft: TaskDraft = {
      id: "kept",
      writer: "me team",
      page: "pg",
      after: { id: "an ID of before", text: "first", at: 0 },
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
      after: { id: "a", text: "first", at: 0 },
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

import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";

import { type TaskPagesEnv, TaskPagesProvider } from "../env";
import type { TaskDetail } from "../model";
import type { TaskPort } from "../port";
import { TasksScreen } from "../screen";
import { detail, person, task } from "./records";

const env: TaskPagesEnv = {
  t: (word, values) =>
    values ? `${word} ${Object.values(values).join(" ")}` : word,
  when: (at) => at.slice(11, 16),
  due: (day) => day,
  language: "en",
  why: (error) => (error as Error).message,
  openLink: vi.fn(),
};

const comment = (over: Partial<TaskDetail["comments"][number]> = {}) => ({
  id: "c",
  by: person("Sam"),
  at: "2026-12-28T14:00:00Z",
  body: "First words",
  ...over,
});

function show(one: TaskDetail, over: Partial<TaskPort> = {}) {
  const port: TaskPort = {
    list: vi.fn(async () => ({ tasks: [task()], unread: [] })),
    get: vi.fn(async () => one),
    documents: vi.fn(async () => [
      { link: "grn:page", state: "read" as const, title: "Plan" },
    ]),
    move: vi.fn(async () => []),
    remove: vi.fn(async () => {}),
    setDue: vi.fn(async () => {}),
    answer: vi.fn(async () => {}),
    comment: vi.fn(async () => {}),
    link: vi.fn(async () => {}),
    change: vi.fn(async () => {}),
    withdraw: vi.fn(async () => {}),
    editComment: vi.fn(async () => {}),
    deleteComment: vi.fn(async () => {}),
    unlink: vi.fn(async () => {}),
    takeBack: vi.fn(async () => {}),
    people: vi.fn(async () => []),
    create: vi.fn(async () => []),
    myBots: vi.fn(async () => []),
    give: vi.fn(async () => []),
    share: vi.fn(async () => {}),
    ...over,
  };
  render(
    <TaskPagesProvider env={env}>
      <TasksScreen port={port} task="t" choose={choose} />
    </TaskPagesProvider>,
  );
  return port;
}

const choose = vi.fn();
const button = (name: RegExp | string) => screen.findByRole("button", { name });
const press = async (name: RegExp | string) =>
  userEvent.click(await button(name));
const pick = async (name: string) =>
  userEvent.click(await screen.findByRole("menuitem", { name }));
const dialog = () => screen.findByRole("alertdialog");
const inDialog = async (name: string) =>
  userEvent.click(within(await dialog()).getByRole("button", { name }));
const box = (name: string) => screen.getByRole("textbox", { name });

describe("rewriting a task", () => {
  const one = detail({ text: "Old words", edits: true, version: 3 });
  const open = async () => {
    await press("taskPages.more");
    await pick("taskPages.edit");
    // The menu is gone, and the keys are the box's.
    await waitFor(() => expect(screen.queryByRole("menu")).toBeNull());
    expect(box("taskPages.draft.title")).toHaveFocus();
  };

  it("sends what changed alone, over the task as it was read", async () => {
    const port = show(one);
    await open();
    expect(await button("taskPages.save")).toBeDisabled();
    await userEvent.type(box("taskPages.draft.title"), " now");
    await press("taskPages.save");
    expect(port.change).toHaveBeenCalledWith(one, { title: "Title now" });
    expect(
      screen.queryByRole("textbox", { name: "taskPages.draft.title" }),
    ).toBeNull();
  });

  it("keeps what was written where it did not go", async () => {
    show(one, {
      change: vi.fn(async () => {
        throw new Error("changed meanwhile");
      }),
    });
    await open();
    await userEvent.type(box("taskPages.draft.text"), " and more");
    await press("taskPages.save");
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "changed meanwhile",
    );
    expect(box("taskPages.draft.text")).toHaveValue("Old words and more");
  });

  it("asks before dropping what was written", async () => {
    show(one);
    await open();
    await userEvent.type(box("taskPages.draft.title"), "!");
    await press("taskPages.title");
    expect(choose).not.toHaveBeenCalled();
    await inDialog("taskPages.discard.keep");
    expect(box("taskPages.draft.title")).toHaveValue("Title!");
    await press("taskPages.cancel");
    await inDialog("taskPages.discard.yes");
    expect(
      screen.queryByRole("textbox", { name: "taskPages.draft.title" }),
    ).toBeNull();
  });

  it("is not offered to who may not", async () => {
    show(detail({ deletes: true }));
    await press("taskPages.more");
    await screen.findByRole("menuitem", { name: "taskPages.delete" });
    expect(
      screen.queryByRole("menuitem", { name: "taskPages.edit" }),
    ).toBeNull();
  });
});

describe("a question the reader asked", () => {
  const asked = detail({
    questions: [
      {
        id: "q",
        text: "Which?",
        buttons: [],
        by: person("Sam"),
        at: "2026-12-28T14:00:00Z",
        yours: false,
        withdrawal: { answerer: "Jin", resumes: true },
      },
    ],
  });

  it("is taken back after asking once", async () => {
    const port = show(asked);
    await press("taskPages.withdraw");
    expect(await dialog()).toHaveTextContent("taskPages.withdraw.about Jin");
    expect(await dialog()).toHaveTextContent("taskPages.withdraw.resumes");
    expect(port.withdraw).not.toHaveBeenCalled();
    await inDialog("taskPages.withdraw.yes");
    expect(port.withdraw).toHaveBeenCalledWith(asked, "q");
  });
});

describe("a comment", () => {
  it("is rewritten by its writer", async () => {
    const one = detail({
      comments: [comment({ mine: true, deletable: true })],
    });
    const port = show(one);
    await press("taskPages.comment.more");
    await pick("taskPages.comment.edit");
    const words = box("taskPages.comment.editing") as HTMLTextAreaElement;
    // What is typed goes after what was written.
    expect(words.selectionStart).toBe(words.value.length);
    await userEvent.type(words, ", better");
    await press("taskPages.save");
    expect(port.editComment).toHaveBeenCalledWith(
      one,
      "c",
      "First words, better",
    );
  });

  it("is deleted after asking once, and not rewritten by another", async () => {
    const one = detail({ comments: [comment({ deletable: true })] });
    const port = show(one);
    await press("taskPages.comment.more");
    expect(
      screen.queryByRole("menuitem", { name: "taskPages.comment.edit" }),
    ).toBeNull();
    await pick("taskPages.delete");
    expect(port.deleteComment).not.toHaveBeenCalled();
    await inDialog("taskPages.delete");
    expect(port.deleteComment).toHaveBeenCalledWith(one, "c");
  });

  it("offers nothing to who may do neither", async () => {
    show(detail({ comments: [comment()] }));
    await screen.findByText("First words");
    expect(
      screen.queryByRole("button", { name: "taskPages.comment.more" }),
    ).toBeNull();
  });
});

describe("what happened to a task", () => {
  it("says why it was handed back, and that not all is here", async () => {
    show(
      detail({
        moreHistory: true,
        moreComments: true,
        history: [
          {
            id: "m",
            move: "return",
            by: person("Jin"),
            at: "2026-12-28T14:00:00Z",
            note: "No access to the sheet",
          },
        ],
      }),
    );
    expect(
      await screen.findByText("taskPages.history.return Jin"),
    ).toBeInTheDocument();
    expect(screen.getByText("No access to the sheet")).toBeInTheDocument();
    expect(screen.getByText("taskPages.moreHistory")).toBeInTheDocument();
    expect(screen.getByText("taskPages.moreComments")).toBeInTheDocument();
  });
});

describe("a linked page", () => {
  it("is unlinked where the reader may", async () => {
    const one = detail({ links: ["grn:page"], unlinks: true });
    const port = show(one);
    await press("taskPages.unlink Plan");
    expect(port.unlink).toHaveBeenCalledWith(one, "grn:page");
  });
});

describe("a task a bot of the reader's has", () => {
  it("is taken back from the menu", async () => {
    const one = detail({ takesBack: true });
    const port = show(one);
    await press("taskPages.more");
    await pick("taskPages.takeBack");
    expect(port.takeBack).toHaveBeenCalledWith(one);
  });

  it("is not offered back where no bot of theirs has it", async () => {
    show(detail({ edits: true }));
    await press("taskPages.more");
    expect(await screen.findByRole("menuitem", { name: "taskPages.edit" }));
    expect(
      screen.queryByRole("menuitem", { name: "taskPages.takeBack" }),
    ).toBeNull();
  });
});

import {
  act,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { describe, expect, it, vi } from "vitest";

import { type TaskPagesEnv, TaskPagesProvider } from "../env";
import type { TaskDetail, TaskSummary } from "../model";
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
  pickDocument: vi.fn(async () => ({ link: "grn:page", title: "Plan" })),
};

function show(
  tasks: readonly TaskSummary[],
  over: Partial<TaskPort> = {},
  one: TaskDetail = detail(),
) {
  const port: TaskPort = {
    list: vi.fn(async () => ({ tasks, unread: [] })),
    get: vi.fn(async () => one),
    documents: vi.fn(async () => []),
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
    people: vi.fn(async () => [
      person("Jin", true),
      { ...person("Sam"), you: true },
    ]),
    create: vi.fn(async () => []),
    myBots: vi.fn(async () => [person("Roa", true)]),
    give: vi.fn(async () => []),
    share: vi.fn(async () => {}),
    ...over,
  };
  function App() {
    const [open, choose] = useState<string>();
    return <TasksScreen port={port} task={open} choose={choose} />;
  }
  render(
    <TaskPagesProvider env={env}>
      <App />
    </TaskPagesProvider>,
  );
  return port;
}

const button = (name: RegExp | string) => screen.findByRole("button", { name });
const openTask = async () => userEvent.click(await button("Title"));

describe("TasksScreen", () => {
  it("counts open and done, and lists each under its tab", async () => {
    show([task(), task({ id: "d", title: "Old", stage: "done" })]);
    expect(
      await screen.findByRole("tab", { name: /taskPages.open\s*1/ }),
    ).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Old" })).toBeNull();
    await userEvent.click(
      screen.getByRole("tab", { name: /taskPages.done\s*1/ }),
    );
    expect(await button("Old")).toBeInTheDocument();
  });

  it("draws a bot's start on the task's line and on its page", async () => {
    const start = { state: "waiting", reason: "turn" };
    show([task({ start })], {}, detail({ start }));
    expect(await screen.findByText("taskPages.start.turn")).toBeInTheDocument();
    await openTask();
    await waitFor(() =>
      expect(
        screen.getByText("taskPages.column.stage", { selector: "dt" })
          .nextElementSibling,
      ).toHaveTextContent("taskPages.start.turn"),
    );
  });

  it("says the list is short of some, and counts none", async () => {
    show([task()], {
      list: vi.fn(async () => ({ tasks: [task()], unread: [], more: true })),
    });
    expect(await screen.findByText("taskPages.moreTasks")).toBeInTheDocument();
    expect(
      screen.getByRole("tab", { name: "taskPages.open" }),
    ).toBeInTheDocument();
  });

  it("says where a search leaves nothing", async () => {
    show([task()]);
    await userEvent.type(await screen.findByRole("searchbox"), "zzz");
    expect(screen.getByText("taskPages.noMatch")).toBeInTheDocument();
  });

  it("moves between tasks by arrow, opens by Enter and leaves by Escape", async () => {
    show([task(), task({ id: "u", title: "Second" })]);
    (await button("Title")).focus();
    await userEvent.keyboard("{ArrowDown}");
    expect(await button("Second")).toHaveFocus();
    await userEvent.keyboard("{ArrowUp}{Enter}");
    expect(await screen.findByRole("heading", { level: 1 })).toHaveTextContent(
      "Title",
    );
    await userEvent.keyboard("{Escape}");
    expect(await button("Second")).toBeInTheDocument();
  });

  it("finishes a task from its menu, opened by the keys", async () => {
    const one = task({ moves: ["finish"] });
    const port = show([one]);
    const line = await button("Title");
    line.focus();
    fireEvent.keyDown(line, { key: "F10", shiftKey: true });
    await userEvent.click(
      screen.getByRole("menuitem", { name: "taskPages.move.finish" }),
    );
    expect(port.move).toHaveBeenCalledWith(one, "finish", undefined);
  });

  it("asks before it deletes", async () => {
    const one = task({ deletes: true });
    const port = show([one]);
    fireEvent.contextMenu(await button("Title"));
    await userEvent.click(
      screen.getByRole("menuitem", { name: "taskPages.delete" }),
    );
    expect(port.remove).not.toHaveBeenCalled();
    await userEvent.click(
      within(screen.getByRole("alertdialog")).getByRole("button", {
        name: "taskPages.delete",
      }),
    );
    expect(port.remove).toHaveBeenCalledWith(one);
  });

  it("holds a move's button while it is on its way and says a refusal", async () => {
    let fail = () => {};
    show(
      [task()],
      {
        move: vi.fn(
          () =>
            new Promise<never>(
              (_, reject) => (fail = () => reject(new Error("changed"))),
            ),
        ),
      },
      detail({ moves: ["finish"] }),
    );
    await openTask();
    const finish = await button("taskPages.move.finish");
    await userEvent.click(finish);
    expect(finish).toBeDisabled();
    await act(async () => fail());
    expect(screen.getByRole("alert")).toHaveTextContent("changed");
    expect(finish).toBeEnabled();
  });

  const asked = detail({
    questions: [
      {
        id: "q",
        text: "Two minutes?",
        buttons: [{ label: "Two", kind: "primary" }],
        by: person("Jin", true),
        at: "2026-12-28T14:31:00Z",
        yours: true,
      },
    ],
  });

  it("answers a question by its button or one line", async () => {
    const port = show([task()], {}, asked);
    await openTask();
    const two = await button("taskPages.answer.recommended Two");
    await userEvent.click(two);
    expect(port.answer).toHaveBeenCalledWith(asked, "q", { button: 0 });
    expect(two).toBeDisabled();
  });

  it("answers a question that takes several with what is ticked", async () => {
    const several = detail({
      questions: [
        {
          ...asked.questions[0],
          context: "287 of 312 payments failed.",
          multiple: true,
          buttons: [
            { label: "Mail", kind: "primary" },
            { label: "Text", kind: "default", note: "Costs a little" },
          ],
        },
      ],
    });
    const port = show([task()], {}, several);
    await openTask();
    expect(
      await screen.findByText("287 of 312 payments failed."),
    ).toBeInTheDocument();
    await userEvent.click(screen.getByRole("checkbox", { name: "Text" }));
    await userEvent.click(await button("taskPages.answer.with 2"));
    expect(port.answer).toHaveBeenCalledWith(several, "q", { picks: [0, 1] });
  });

  it("offers no answer to a question that is another's", async () => {
    show(
      [task()],
      {},
      detail({ questions: [{ ...asked.questions[0], yours: false }] }),
    );
    await openTask();
    expect(await screen.findByText("Two minutes?")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /Two/ })).toBeNull();
  });

  it.each([
    ["an open question with outside words", { outside: true }, true],
    ["one without", { outside: false }, false],
    [
      "an ended one",
      { outside: true, outcome: { at: "2026-12-28", takenBack: true } },
      true,
    ],
  ])("says of %s whether outside words are in it", async (_, over, said) => {
    show(
      [task()],
      {},
      detail({ questions: [{ ...asked.questions[0], ...over }] }),
    );
    await openTask();
    expect(await screen.findByText("Two minutes?")).toBeInTheDocument();
    expect(screen.queryByText("taskPages.outside") !== null).toBe(said);
  });

  it("says where later questions are not shown", async () => {
    show([task()], {}, detail({ moreQuestions: true }));
    await openTask();
    expect(
      await screen.findByText("taskPages.moreQuestions"),
    ).toBeInTheDocument();
  });

  it("sends a comment on Enter and keeps one that did not go", async () => {
    let down = true;
    const port = show([task()], {
      comment: vi.fn(async () => {
        if (down) throw new Error("offline");
      }),
    });
    await openTask();
    const box = await screen.findByRole("textbox", {
      name: "taskPages.comment",
    });
    await userEvent.type(box, "Done");
    fireEvent.keyDown(box, { key: "Enter", isComposing: true });
    expect(port.comment).not.toHaveBeenCalled();
    await userEvent.keyboard("{Enter}");
    expect(box).toHaveValue("Done");
    down = false;
    await userEvent.keyboard("{Enter}");
    expect(port.comment).toHaveBeenLastCalledWith(detail(), "Done");
    expect(box).toHaveValue("");
  });

  it("links a picked page and gives the task on", async () => {
    const one = detail({ writes: true, moves: ["assign"], givable: true });
    const port = show([task()], {}, one);
    await openTask();
    await userEvent.click(await button("taskPages.link"));
    expect(port.link).toHaveBeenCalledWith(one, "grn:page");
    expect(await button("Sam")).toHaveAttribute(
      "title",
      "taskPages.assign.change",
    );
    await userEvent.click(await button("Sam"));
    await userEvent.click(await screen.findByRole("menuitem", { name: /Jin/ }));
    expect(port.move).toHaveBeenCalledWith(one, "assign", "Jin");
    await userEvent.click(await button("taskPages.give"));
    await userEvent.click(await screen.findByRole("menuitem", { name: /Roa/ }));
    expect(port.give).toHaveBeenCalledWith(one, "Roa");
  });

  it("says at the end of a list of bots why one is not in it", async () => {
    const one = detail({ givable: true });
    env.leftOut = "left out";
    try {
      show([task()], {}, one);
      await openTask();
      await userEvent.click(await button("taskPages.give"));
      await screen.findByRole("menuitem", { name: /Roa/ });
      expect(screen.getByText("left out")).toBeInTheDocument();
    } finally {
      delete env.leftOut;
    }
  });

  it("makes a task with answer buttons, once, under one ID", async () => {
    let down = true;
    const create = vi.fn<TaskPort["create"]>(async () => {
      if (down) throw new Error("offline");
      return [];
    });
    show([task()], { create });
    await userEvent.click(await button("taskPages.new"));
    const make = await button("taskPages.create");
    expect(make).toBeDisabled();
    await userEvent.type(
      screen.getByRole("textbox", { name: "taskPages.draft.title" }),
      "Notice",
    );
    await userEvent.click(await button("taskPages.draft.addButton"));
    await userEvent.type(
      screen.getByRole("textbox", { name: "taskPages.draft.button" }),
      "Yes",
    );
    await userEvent.click(make);
    expect(screen.getByRole("alert")).toHaveTextContent("offline");
    down = false;
    await userEvent.click(make);
    expect(create.mock.calls[1][0]).toEqual({
      id: create.mock.calls[0][0].id,
      title: "Notice",
      assignee: "Sam",
      links: [],
      buttons: [{ label: "Yes", kind: "primary" }],
    });
    await waitFor(() =>
      expect(screen.queryByRole("textbox", { name: /draft/ })).toBeNull(),
    );
  });

  it("keeps what was written when the window is left, not when given up", async () => {
    show([task()]);
    await userEvent.click(await button("taskPages.new"));
    const title = () =>
      screen.getByRole("textbox", { name: "taskPages.draft.title" });
    await userEvent.type(title(), "Half");
    await userEvent.keyboard("{Escape}");
    await userEvent.click(await button("taskPages.new"));
    expect(title()).toHaveValue("Half");
    await userEvent.click(await button("taskPages.cancel"));
    await userEvent.click(await button("taskPages.new"));
    expect(title()).toHaveValue("");
  });

  const titleBox = () =>
    screen.getByRole("textbox", { name: "taskPages.draft.title" });

  it.each([
    ["Escape", () => userEvent.keyboard("{Escape}")],
    [
      "the other button",
      async () => {
        await userEvent.click(await button("taskPages.cancel"));
      },
    ],
  ])("gives the focus back to what opened it, left by %s", async (_, leave) => {
    show([task()]);
    const opener = await button("taskPages.new");
    await userEvent.click(opener);
    expect(titleBox()).toHaveFocus();
    await leave();
    await waitFor(() => expect(opener).toHaveFocus());
  });

  it("stays open on the Escape that ends a composed character", async () => {
    show([task()]);
    await userEvent.click(await button("taskPages.new"));
    fireEvent.keyDown(titleBox(), { key: "Escape", isComposing: true });
    expect(screen.getByRole("dialog")).toBeInTheDocument();
  });

  it("keeps the Tab key inside the window", async () => {
    show([task()]);
    await userEvent.click(await button("taskPages.new"));
    const window = screen.getByRole("dialog");
    for (let press = 0; press < 12; press++) {
      await userEvent.tab();
      expect(window).toContainElement(document.activeElement as HTMLElement);
    }
  });

  it("keeps what was written through a press outside the window", async () => {
    show([task()]);
    await userEvent.click(await button("taskPages.new"));
    await userEvent.type(titleBox(), "Half");
    await userEvent.click(
      document.querySelector<HTMLElement>('[data-slot="dialog-overlay"]')!,
    );
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    await userEvent.click(await button("taskPages.new"));
    expect(titleBox()).toHaveValue("Half");
  });

  it("empties the linked pages when the task becomes the reader's own", async () => {
    const port = show([task()], { beside: "Acme" });
    await userEvent.click(await button("taskPages.new"));
    await userEvent.type(titleBox(), "Mine");
    await userEvent.click(await button("taskPages.draft.link"));
    expect(await screen.findByText("Plan")).toBeInTheDocument();
    await userEvent.click(
      screen.getByRole("combobox", { name: "taskPages.kind" }),
    );
    await userEvent.click(
      screen.getByRole("option", { name: "taskPages.personal" }),
    );
    expect(screen.queryByText("Plan")).toBeNull();
    expect(
      screen.queryByRole("button", { name: "taskPages.draft.link" }),
    ).toBeNull();
    await userEvent.click(await button("taskPages.create"));
    expect(port.create).toHaveBeenCalledWith(
      expect.objectContaining({ links: [] }),
    );
  });

  it("picks a due day on its chip, and takes it off again", async () => {
    const port = show([task()]);
    await userEvent.click(await button("taskPages.new"));
    await userEvent.type(titleBox(), "Dated");
    await userEvent.click(await button("taskPages.draft.due"));
    await userEvent.click(
      document.querySelector<HTMLElement>('[aria-current="date"]')!,
    );
    await userEvent.click(await button("taskPages.draft.clearDue"));
    expect(await button("taskPages.draft.due")).toBeInTheDocument();
    await userEvent.click(await button("taskPages.draft.due"));
    await userEvent.click(
      document.querySelector<HTMLElement>('[aria-current="date"]')!,
    );
    await userEvent.click(await button("taskPages.create"));
    expect(port.create).toHaveBeenCalledWith(
      expect.objectContaining({ due: expect.stringMatching(/^\d{4}-/) }),
    );
  });

  it("asks in the middle where the task it made has no line", async () => {
    const share = vi.fn(async () => {});
    show([task()], {
      create: vi.fn(async () => [
        { link: "grn:page", title: "Plan", to: "Jin" },
      ]),
      share,
    });
    await userEvent.click(await button("taskPages.new"));
    await userEvent.type(titleBox(), "Shared");
    await userEvent.click(await button("taskPages.create"));
    const ask = await screen.findByRole(
      "dialog",
      { name: "taskPages.share.title Jin" },
      { timeout: 3000 },
    );
    expect(ask).toHaveTextContent("Plan");
    expect(ask).toHaveTextContent("taskPages.share.role");
    expect(share).not.toHaveBeenCalled();
    await userEvent.click(
      within(ask).getByRole("button", { name: "taskPages.share.yes" }),
    );
    expect(share).toHaveBeenCalledWith(expect.any(String), "grn:page");
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  });

  it("says nothing is here yet, with the way to make one", async () => {
    show([]);
    expect(await screen.findByText("taskPages.empty")).toBeInTheDocument();
    expect(
      screen.getAllByRole("button", { name: "taskPages.new" }),
    ).toHaveLength(1);
  });

  it("neither counts nor calls empty what it did not all read", async () => {
    show([], {
      list: vi.fn(async () => ({
        tasks: [],
        unread: [{ id: "o", name: "Acme", why: "failed" as const }],
      })),
    });
    expect(
      await screen.findByText("taskPages.orgFailed Acme"),
    ).toBeInTheDocument();
    expect(screen.queryByText("taskPages.empty")).toBeNull();
    expect(screen.queryByRole("button", { name: "taskPages.new" })).toBeNull();
    expect(screen.queryByRole("tab")).toBeNull();
  });

  it("does not count the tasks listed beside an organization it did not read", async () => {
    show([task()], {
      list: vi.fn(async () => ({
        tasks: [task()],
        unread: [{ id: "o", name: "Acme", why: "failed" as const }],
      })),
    });
    const tabs = await screen.findAllByRole("tab");
    expect(tabs.map((one) => one.textContent)).toEqual([
      "taskPages.open",
      "taskPages.done",
    ]);
    await userEvent.click(tabs[1]);
    expect(screen.queryByText("taskPages.empty")).toBeNull();
  });

  it("gives a new task to the reader, and to no one once the chosen one is gone", async () => {
    let people = [person("Jin", true), { ...person("Sam"), you: true }];
    const port = show([task()], {
      beside: "Acme",
      people: vi.fn(async () => people),
    });
    await userEvent.click(await button("taskPages.new"));
    const to = () =>
      screen.getByRole("combobox", { name: "taskPages.draft.assignee" });
    await waitFor(() => expect(to()).toHaveTextContent("Sam"));
    await userEvent.type(
      screen.getByRole("textbox", { name: "taskPages.draft.title" }),
      "Plan",
    );
    await userEvent.click(to());
    await userEvent.click(screen.getByRole("option", { name: /Jin/ }));
    people = [{ ...person("Sam"), you: true }];
    await userEvent.keyboard("{Escape}");
    await userEvent.click(await button("taskPages.new"));
    await waitFor(async () =>
      expect(await button("taskPages.create")).toBeDisabled(),
    );
    expect(to()).toHaveTextContent("taskPages.draft.assignee");
    expect(port.create).not.toHaveBeenCalled();
  });

  it("chooses no one where the reader is not among them", async () => {
    show([task()], { people: vi.fn(async () => [person("Jin", true)]) });
    await userEvent.click(await button("taskPages.new"));
    await userEvent.type(
      screen.getByRole("textbox", { name: "taskPages.draft.title" }),
      "Plan",
    );
    expect(await button("taskPages.create")).toBeDisabled();
  });

  it("hands a task back once why is written, and keeps it where that fails", async () => {
    let down = true;
    const port = show(
      [task()],
      {
        move: vi.fn(async () => {
          if (down) throw new Error("refused");
          return [];
        }),
      },
      detail({ moves: ["return"] }),
    );
    await openTask();
    await userEvent.click(await button("taskPages.more"));
    await userEvent.click(
      await screen.findByRole("menuitem", { name: "taskPages.move.return" }),
    );
    const send = within(screen.getByRole("dialog")).getByRole("button", {
      name: "taskPages.move.return",
    });
    const why = screen.getByRole("textbox", { name: "taskPages.return.why" });
    expect(send).toBeDisabled();
    await userEvent.type(why, "   ");
    expect(send).toBeDisabled();
    expect(port.move).not.toHaveBeenCalled();
    await userEvent.type(why, "not mine");
    await userEvent.click(send);
    expect(await screen.findByRole("alert")).toHaveTextContent("refused");
    expect(why).toHaveValue("   not mine");
    down = false;
    await userEvent.click(send);
    expect(port.move).toHaveBeenLastCalledWith(
      expect.objectContaining({ id: "t" }),
      "return",
      undefined,
      "not mine",
    );
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  });

  it("changes the day a task is due where the reader may", async () => {
    const port = show([task()], {}, detail({ redates: true }));
    await openTask();
    await userEvent.click(await button("taskPages.draft.due"));
    await userEvent.click(
      document.querySelector<HTMLElement>('[aria-current="date"]')!,
    );
    expect(port.setDue).toHaveBeenCalledWith(
      expect.objectContaining({ id: "t" }),
      expect.stringMatching(/^\d{4}-\d{2}-\d{2}$/),
    );
  });

  it("shows a due day that the reader may not change as words alone", async () => {
    show([task()], {}, detail({ due: "2027-01-08" }));
    await openTask();
    expect(await screen.findByText("2027-01-08")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "2027-01-08" })).toBeNull();
  });

  it("says an organization's tasks are being moved and reads again after the named time", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    try {
      let moving = true;
      const port = show([], {
        list: vi.fn(async () => ({
          tasks: [],
          unread: moving
            ? [
                {
                  id: "o",
                  name: "Acme",
                  why: "moving" as const,
                  retryAfter: 40,
                },
              ]
            : [],
        })),
      });
      expect(
        await screen.findByText("taskPages.orgMoving Acme"),
      ).toBeInTheDocument();
      moving = false;
      await act(() => vi.advanceTimersByTimeAsync(39_000));
      expect(port.list).toHaveBeenCalledTimes(1);
      await act(() => vi.advanceTimersByTimeAsync(1_000));
      expect(screen.queryByText("taskPages.orgMoving Acme")).toBeNull();
    } finally {
      vi.useRealTimers();
    }
  });

  it("says a failed read and reads again when asked", async () => {
    let down = true;
    show([], {
      list: vi.fn(async () => {
        if (down) throw new Error("offline");
        return { tasks: [], unread: [] };
      }),
    });
    expect(await screen.findByText("taskPages.failed")).toBeInTheDocument();
    down = false;
    await userEvent.click(await button("taskPages.retry"));
    expect(await screen.findByText("taskPages.empty")).toBeInTheDocument();
  });

  it("asks whether to share a page the new assignee cannot read", async () => {
    let fail = true;
    const share = vi.fn(async () => {
      if (fail) throw new Error("offline");
    });
    const one = detail({ moves: ["assign"] });
    const move = vi.fn(async () => [
      { link: "grn:page", title: "Plan", to: "Jin" },
    ]);
    show([task()], { move, share }, one);
    await openTask();
    await userEvent.click(await button("Sam"));
    await userEvent.click(await screen.findByRole("menuitem", { name: /Jin/ }));
    const ask = await screen.findByRole("dialog");
    expect(ask).toHaveAccessibleName("taskPages.share.title Jin");
    expect(ask).toHaveTextContent("Plan");
    expect(ask).toHaveTextContent("taskPages.share.role");
    // Under the assignee of the open task, not the hidden list's line.
    const marked = document.querySelectorAll("[data-asked]");
    expect(marked).toHaveLength(1);
    expect(marked[0].tagName).toBe("DD");
    const yes = within(ask).getByRole("button", {
      name: "taskPages.share.yes",
    });
    await userEvent.click(yes);
    expect(await within(ask).findByRole("alert")).toHaveTextContent("offline");
    fail = false;
    await userEvent.click(yes);
    expect(share).toHaveBeenLastCalledWith(one.id, "grn:page");
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  });

  it.each([
    ["Escape", () => userEvent.keyboard("{Escape}")],
    ["a press elsewhere", () => userEvent.click(document.body)],
    [
      "the other button",
      () =>
        userEvent.click(
          screen.getByRole("button", { name: "taskPages.share.no" }),
        ),
    ],
  ])("closes the share question by %s and shares nothing", async (_, leave) => {
    const share = vi.fn(async () => {});
    const move = vi.fn(async () => [
      { link: "grn:page", title: "Plan", to: "Jin" },
    ]);
    show([task()], { move, share }, detail({ moves: ["assign"] }));
    await openTask();
    await userEvent.click(await button("Sam"));
    await userEvent.click(await screen.findByRole("menuitem", { name: /Jin/ }));
    await screen.findByRole("dialog");
    await leave();
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(share).not.toHaveBeenCalled();
    expect(document.querySelector("[data-asked]")).toBeNull();
  });

  it("narrows to the reader's own tasks, and makes one of theirs", async () => {
    const port = show(
      [task(), task({ id: "p", title: "Own", personal: true })],
      { beside: "Acme" },
    );
    await userEvent.click(await button("taskPages.kind"));
    await userEvent.click(
      screen.getByRole("menuitemradio", { name: "taskPages.personal" }),
    );
    expect(screen.queryByRole("button", { name: "Title" })).toBeNull();
    expect(screen.getByRole("button", { name: "Own" })).toBeInTheDocument();

    // The window starts as the list is narrowed.
    await userEvent.click(await button("taskPages.new"));
    expect(
      screen.getByRole("combobox", { name: "taskPages.kind" }),
    ).toHaveTextContent("taskPages.personal");
    expect(port.people).toHaveBeenLastCalledWith(true);
    expect(screen.queryByRole("button", { name: "taskPages.link" })).toBeNull();
    await userEvent.type(
      screen.getByRole("textbox", { name: "taskPages.draft.title" }),
      "Mine",
    );
    await userEvent.click(await button("taskPages.create"));
    expect(port.create).toHaveBeenCalledWith(
      expect.objectContaining({ title: "Mine", personal: true }),
    );
  });

  it("starts a task as the organization's, and takes another kind", async () => {
    const port = show([task()], { beside: "Acme" });
    await userEvent.click(await button("taskPages.new"));
    const kind = screen.getByRole("combobox", { name: "taskPages.kind" });
    expect(kind).toHaveTextContent("Acme");
    await userEvent.click(kind);
    await userEvent.click(
      screen.getByRole("option", { name: "taskPages.personal" }),
    );
    expect(port.people).toHaveBeenLastCalledWith(true);
  });

  it("shows a task's kind, and offers no change of it", async () => {
    show(
      [task({ personal: true })],
      { beside: "Acme" },
      detail({ personal: true }),
    );
    await userEvent.click(await button(/^Title/));
    const name = await screen.findByText("taskPages.kind", { selector: "dt" });
    expect(name.nextElementSibling).toHaveTextContent("taskPages.personal");
    expect(
      screen.queryByRole("combobox", { name: "taskPages.kind" }),
    ).toBeNull();
    expect(
      screen.queryByRole("button", { name: "taskPages.personal" }),
    ).toBeNull();
  });
});

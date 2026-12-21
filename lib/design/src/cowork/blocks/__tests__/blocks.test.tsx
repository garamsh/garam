import {
  act,
  fireEvent,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import {
  env,
  expectTouchSized,
  makePage,
  mount,
} from "../../../testing/cowork";
import type { BotBlockActions } from "../../bot/bot-block";
import { CoworkProvider } from "../../env/env";
import { typing } from "../../editor/typing";
import type { Block, Page } from "../../port/model";
import { Blocks, type BlocksActions } from "../blocks";

const p = (id: string, text: string, over: Partial<Block> = {}): Block => ({
  id,
  type: "p",
  text,
  by: "me",
  ...over,
});

const actions = (over: Partial<BlocksActions> = {}): BlocksActions => ({
  go: vi.fn(),
  setBlocks: vi.fn(),
  setView: vi.fn(),
  createPage: vi.fn(async () => "made"),
  pickPage: vi.fn(),
  focusTitle: vi.fn(),
  ...over,
});
const botActions = (over: Partial<BotBlockActions> = {}): BotBlockActions => ({
  bots: ["loa"],
  ask: vi.fn(),
  takeBack: vi.fn(),
  taskStart: () => undefined,
  ...over,
});

function body(
  blocks: Block[],
  over: {
    readOnly?: boolean;
    a?: BlocksActions;
    bot?: ReturnType<typeof botActions>;
    bots?: string;
  } = {},
) {
  const a = over.a ?? actions();
  const bot = over.bot ?? botActions();
  const page: Page = makePage("pg", { blocks });
  const utils = mount(
    <Blocks
      page={page}
      readOnly={over.readOnly ?? false}
      titleOf={(id) => (id === "other" ? "Other page" : undefined)}
      bot="loa"
      actions={a}
      botActions={bot}
    />,
  );
  return { ...utils, a, bot };
}

const line = (name = "block.p") => screen.getAllByRole("textbox", { name })[0];
const caretAt = (el: HTMLElement, offset: number) => {
  const node = el.firstChild ?? el;
  const range = document.createRange();
  range.setStart(node, offset);
  range.collapse(true);
  const sel = getSelection()!;
  sel.removeAllRanges();
  sel.addRange(range);
};
const type = (el: HTMLElement, text: string) => {
  el.textContent = text;
  fireEvent.input(el);
};

beforeEach(() => {
  // jsdom lays nothing out, so a range has no box of its own.
  Range.prototype.getClientRects = () =>
    [] as unknown as ReturnType<Range["getClientRects"]>;
  Range.prototype.getBoundingClientRect = () => new DOMRect(0, 0, 0, 0);
});

afterEach(() => {
  vi.useRealTimers();
  act(() => {
    typing.leave();
    typing.show("a", null);
    typing.cell("t", null);
  });
});

describe("what a line is turned into as it is typed", () => {
  it("keeps the words of a line as they are typed", () => {
    const { a } = body([p("a", "")]);
    type(line(), "hello");
    expect(a.setBlocks).toHaveBeenCalledWith([p("a", "hello")]);
  });

  it("turns three dashes into a divider with a line after it", () => {
    const { a } = body([p("a", "")]);
    type(line(), "---");
    const next = (a.setBlocks as ReturnType<typeof vi.fn>).mock
      .calls[0][0] as Block[];
    expect(next.map((b) => b.type)).toEqual(["divider", "p"]);
    expect(next[0].id).toBe("a");
  });

  it("turns '# ' at a line's start into a heading and drops the marker", () => {
    const { a } = body([p("a", "")]);
    type(line(), "# Title");
    expect(a.setBlocks).toHaveBeenCalledWith([
      expect.objectContaining({ id: "a", type: "h1", text: "Title" }),
    ]);
  });

  it("splits a line at the caret on Enter, the rest becoming the next line", () => {
    const { a } = body([p("a", "hello world")]);
    const el = line();
    caretAt(el, 5);
    fireEvent.keyDown(el, { key: "Enter" });
    const next = (a.setBlocks as ReturnType<typeof vi.fn>).mock
      .calls[0][0] as Block[];
    expect(next.map((b) => b.text)).toEqual(["hello", " world"]);
  });

  it("joins a line to the one above on Backspace at its start", () => {
    const { a } = body([p("a", "one"), p("b", "two")]);
    const el = screen.getAllByRole("textbox", { name: "block.p" })[1];
    caretAt(el, 0);
    fireEvent.keyDown(el, { key: "Backspace" });
    const next = (a.setBlocks as ReturnType<typeof vi.fn>).mock
      .calls[0][0] as Block[];
    expect(next).toEqual([p("a", "onetwo")]);
  });

  it("leaves a character being composed alone: Enter during composition splits nothing", () => {
    const { a } = body([p("a", "hello")]);
    const el = line();
    caretAt(el, 2);
    fireEvent.keyDown(el, { key: "Enter", keyCode: 229 });
    expect(a.setBlocks).not.toHaveBeenCalled();
  });
});

describe("a character composed in the body", () => {
  const compose = (el: Element, type: string) =>
    act(() => {
      el.dispatchEvent(new CompositionEvent(type, { bubbles: true }));
    });

  it("writes nothing to the page and nothing into the line until the character is finished", () => {
    const { a } = body([p("a", "")]);
    const el = line();
    el.focus();
    compose(el, "compositionstart");
    const seen = new MutationObserver(() => {});
    el.textContent = "ㅎ";
    seen.observe(el, {
      childList: true,
      characterData: true,
      subtree: true,
      attributes: true,
    });
    fireEvent.input(el);
    expect(seen.takeRecords()).toHaveLength(0);
    expect(a.setBlocks).not.toHaveBeenCalled();
    seen.disconnect();

    el.textContent = "한";
    fireEvent.input(el);
    compose(el, "compositionend");
    expect(a.setBlocks).toHaveBeenCalledTimes(1);
    expect(a.setBlocks).toHaveBeenCalledWith([p("a", "한")]);
  });

  it("is not made read-only under the caret when a bot starts writing in that line", () => {
    body([p("a", "hello there")]);
    const el = line();
    el.focus();
    compose(el, "compositionstart");
    act(() => typing.show("a", 5));
    expect(el).toHaveAttribute("contenteditable", "true");
    compose(el, "compositionend");
    expect(line()).toHaveAttribute("contenteditable", "false");
    act(() => typing.show("a", null));
    expect(line()).toHaveAttribute("contenteditable", "true");
  });
});

describe("the lines of other kinds", () => {
  it("ticks a to-do and reads the page a line names by its title, opening it on a press", async () => {
    const { a } = body([
      { id: "t", type: "todo", text: "ship it", by: "me" },
      { id: "l", type: "page", text: "", by: "me", ref: "other" },
    ]);
    await userEvent.click(screen.getByRole("checkbox"));
    expect(a.setBlocks).toHaveBeenCalledWith([
      expect.objectContaining({ id: "t", checked: true }),
      expect.objectContaining({ id: "l" }),
    ]);
    await userEvent.click(screen.getByRole("button", { name: "Other page" }));
    expect(a.go).toHaveBeenCalledWith("other");
  });

  it("shows a table's rows, a file's name and size, and a canvas with its hint", () => {
    body([
      {
        id: "t",
        type: "table",
        text: "",
        by: "loa",
        rows: [
          ["No.", "Line"],
          ["1", "first"],
        ],
      },
      {
        id: "f",
        type: "file",
        text: "",
        by: "me",
        file: { name: "plan.pdf", size: 2048, type: "application/pdf" },
      },
      { id: "c", type: "canvas", text: "", by: "me", strokes: [] },
    ]);
    const table = screen.getByRole("table");
    expect(within(table).getByText("first")).toBeVisible();
    expect(screen.getByText("plan.pdf")).toBeVisible();
    expect(screen.getByText("2 KB")).toBeVisible();
    expect(screen.getByText("canvas.hint")).toBeVisible();
  });

  it("has no handles and no writing where the page is read-only", () => {
    body([p("a", "fixed")], { readOnly: true });
    expect(line()).toHaveAttribute("aria-readonly", "true");
    expect(screen.queryByRole("button", { name: "lineMenu" })).toBeNull();
  });

  it("gives every press 44px with a finger", () => {
    const { container } = body([
      p("a", "one"),
      { id: "t", type: "todo", text: "two", by: "me" },
    ]);
    expectTouchSized(container);
  });
});

describe("a line's handle", () => {
  it("moves a line down from its menu, and offers no move up for the first", async () => {
    const { a } = body([p("a", "one"), p("b", "two")]);
    const handles = screen.getAllByRole("button", { name: "lineMenu" });
    await userEvent.click(handles[0]);
    expect(screen.getByRole("menuitem", { name: /moveUp/ })).toHaveAttribute(
      "aria-disabled",
      "true",
    );
    await userEvent.click(screen.getByRole("menuitem", { name: /moveDown/ }));
    expect(a.setBlocks).toHaveBeenCalledWith([p("b", "two"), p("a", "one")]);
  });

  it("removes a line from its menu, leaving one empty line where it was the only one", async () => {
    const { a } = body([p("a", "one")]);
    await userEvent.click(screen.getByRole("button", { name: "lineMenu" }));
    await userEvent.click(screen.getByRole("menuitem", { name: "removeLine" }));
    const next = (a.setBlocks as ReturnType<typeof vi.fn>).mock
      .calls[0][0] as Block[];
    expect(next).toHaveLength(1);
    expect(next[0]).toMatchObject({ type: "p", text: "" });
    expect(next[0].id).not.toBe("a");
  });
});

describe("files dropped on the body", () => {
  it("becomes a file line after the line it lands on", async () => {
    const { a, container } = body([p("a", "one"), p("b", "two")]);
    const file = new File(["x"], "note.txt", { type: "text/plain" });
    const row = container.querySelector("[data-block=a]")!;
    fireEvent.drop(row, { dataTransfer: { files: [file], types: ["Files"] } });
    await waitFor(() => expect(a.setBlocks).toHaveBeenCalled());
    const next = (a.setBlocks as ReturnType<typeof vi.fn>).mock
      .calls[0][0] as Block[];
    expect(next.map((b) => b.type)).toEqual(["p", "file", "p"]);
    expect(next[1].file).toMatchObject({ name: "note.txt", size: 1 });
  });

  it("lands among the lines the page has when the file has been read, not those it had at the drop", async () => {
    const a = actions();
    const render = (blocks: Block[]) => (
      <Blocks
        page={makePage("pg", { blocks })}
        readOnly={false}
        titleOf={() => undefined}
        bot="loa"
        actions={a}
        botActions={botActions()}
      />
    );
    const { container, rerender } = mount(render([p("a", "one")]));
    const image = new File(["x"], "pic.png", { type: "image/png" });
    fireEvent.drop(container.querySelector("[data-block=a]")!, {
      dataTransfer: { files: [image], types: ["Files"] },
    });
    // The page gains a line while the picture is still being read.
    rerender(
      <CoworkProvider env={env}>
        {render([p("a", "one"), p("c", "later")])}
      </CoworkProvider>,
    );
    await waitFor(() => expect(a.setBlocks).toHaveBeenCalled());
    const next = (a.setBlocks as ReturnType<typeof vi.fn>).mock
      .calls[0][0] as Block[];
    expect(next.map((b) => b.id)).toContain("c");
    expect(next.map((b) => b.type)).toEqual(["p", "file", "p"]);
  });

  it("takes none where the page is read-only", () => {
    const { a, container } = body([p("a", "one")], { readOnly: true });
    const file = new File(["x"], "note.txt", { type: "text/plain" });
    fireEvent.drop(container.querySelector("[data-block=a]")!, {
      dataTransfer: { files: [file], types: ["Files"] },
    });
    expect(a.setBlocks).not.toHaveBeenCalled();
  });
});

describe("a bot writing in the body", () => {
  it("shows the words it has written so far, its name tag at their end, and no writing in that line", () => {
    body([p("a", "hello there")]);
    act(() => {
      typing.show("a", 5);
      typing.moveCursor("a");
    });
    expect(line()).toHaveTextContent("hello");
    expect(line()).not.toHaveTextContent("there");
    expect(line()).toHaveAttribute("aria-readonly", "true");
    expect(screen.getByText("botCursor bot=Me n=1")).toBeInTheDocument();
  });

  it("names the bot that wrote the line and the line as a reader counts it, not counting its own line", () => {
    body([
      p("a", "one"),
      {
        id: "bb",
        type: "bot",
        text: "",
        by: "loa",
        bot: { who: "loa", ask: "x", state: "working" },
      },
      p("c", "three", { by: "loa", writing: "loa" }),
    ]);
    act(() => typing.moveCursor("c"));
    expect(screen.getByText("botCursor bot=Loa n=2")).toBeInTheDocument();
  });

  it("goes when the cursor leaves", () => {
    vi.useFakeTimers();
    body([p("a", "hello")]);
    act(() => typing.moveCursor("a"));
    expect(screen.getByText(/botCursor/)).toBeInTheDocument();
    act(() => typing.leave());
    act(() => {
      vi.advanceTimersByTime(200);
    });
    expect(screen.queryByText(/botCursor/)).toBeNull();
    vi.useRealTimers();
  });

  it("fills a table cell by cell where the bot is writing it", () => {
    body([
      {
        id: "t",
        type: "table",
        text: "",
        by: "loa",
        rows: [
          ["No.", "Line"],
          ["1", "first"],
          ["2", "second"],
        ],
      },
    ]);
    act(() => typing.cell("t", { row: 1, col: 1, chars: 2 }));
    const table = screen.getByRole("table");
    expect(within(table).getByText("fi")).toBeVisible();
    expect(within(table).queryByText("first")).toBeNull();
    expect(within(table).queryByText("second")).toBeNull();
  });
});

describe("a bot's line", () => {
  const asking: Block = {
    id: "bb",
    type: "bot",
    text: "",
    by: "me",
    bot: { who: "loa", ask: "", state: "asking" },
  };

  it("hands the ask to the bot on Enter", async () => {
    const { bot } = body([p("a", "x"), asking]);
    await userEvent.type(
      screen.getByRole("textbox", { name: "askBot bot=Loa" }),
      "sum up{Enter}",
    );
    expect(bot.ask).toHaveBeenCalledWith("bb", "loa", "sum up");
  });

  it("closes an empty field on Backspace and puts the caret on the line above", async () => {
    const { a } = body([p("a", "x"), asking]);
    await userEvent.type(
      screen.getByRole("textbox", { name: "askBot bot=Loa" }),
      "{Backspace}",
    );
    expect(a.setBlocks).toHaveBeenCalledWith([p("a", "x")]);
  });

  it("shows a task done with its lines and offers to take it back once", async () => {
    const { bot } = body(
      [
        {
          ...asking,
          bot: {
            who: "loa",
            ask: "sum up",
            state: "done",
            lines: 3,
            doneAt: 1,
          },
        },
      ],
      { bot: botActions({ taskStart: () => 7 }) },
    );
    expect(screen.getByText(/botDone bot=Loa/)).toHaveTextContent(
      "botLines n=3",
    );
    await userEvent.click(screen.getByRole("button", { name: "undo" }));
    expect(bot.takeBack).toHaveBeenCalledWith("loa", 7);
  });

  it("offers no take-back where the task's start is no longer in the history", () => {
    body([
      {
        ...asking,
        bot: { who: "loa", ask: "sum up", state: "done", lines: 3, doneAt: 1 },
      },
    ]);
    expect(screen.queryByRole("button", { name: "undo" })).toBeNull();
  });
});

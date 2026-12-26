import {
  act,
  fireEvent,
  screen,
  waitFor,
  within,
  render,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import {
  env,
  expectTouchSized,
  makePage,
  mount,
} from "../../../testing/cowork";
import { CoworkProvider } from "../../env/env";
import { fileOf, held, memoryFiles, refusal } from "../../../testing/files";
import type { BotBlockActions } from "../../bot/bot-block";
import type { CoworkEnv } from "../../env/env";
import { fromMarkdown, toMarkdown } from "../../editor/markdown";
import { uploadsOf } from "../../files/upload";
import { typing } from "../../editor/typing";
import type { SlashExtra } from "../../editor/slash-menu";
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
    env?: Partial<CoworkEnv>;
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
    over.env,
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

  it("shows a table's rows, an old file line's name, and a canvas with its hint", () => {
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
        file: { name: "plan.pdf" },
      },
      { id: "c", type: "canvas", text: "", by: "me", strokes: [] },
    ]);
    const table = screen.getByRole("table");
    expect(within(table).getByText("first")).toBeVisible();
    expect(screen.getByText("plan.pdf")).toBeVisible();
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

describe("a file line of an older body", () => {
  it("is drawn as a file's card, with nothing to take", () => {
    body([p("f", "", { type: "file", file: { name: "old.pdf" } })]);

    const card = screen.getByRole("figure", { name: "old.pdf" });
    expect(card).toHaveTextContent("old.pdf");
    expect(within(card).queryByRole("button")).toBeNull();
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
  const note = new File(["xxxx"], "note.txt", { type: "text/plain" });
  const drop = (container: HTMLElement, ...files: File[]) =>
    fireEvent.drop(container.querySelector("[data-block=a]")!, {
      dataTransfer: { files, types: ["Files"] },
    });
  // The body as an app keeps it, drawn again as it is changed.
  function Kept({
    start,
    keep,
  }: {
    start: Block[];
    keep: (blocks: Block[]) => void;
  }) {
    const [blocks, setBlocks] = useState(start);
    return (
      <Blocks
        page={makePage("pg", { blocks })}
        readOnly={false}
        titleOf={() => undefined}
        actions={actions({
          setBlocks: (next) => {
            keep(next);
            setBlocks(next);
          },
        })}
        botActions={botActions()}
      />
    );
  }
  const written = (keep: ReturnType<typeof vi.fn>) =>
    toMarkdown(keep.mock.lastCall![0] as Block[], () => "");

  it("asks a named file again once the page is brought back", async () => {
    const { port, pages } = memoryFiles();
    pages.set("f1", fileOf({ name: "before.txt" }));
    const at = (stamp: number) => (
      <CoworkProvider env={{ ...env, files: port }}>
        <Blocks
          page={makePage("pg", {
            blocks: [p("a", "before.txt", { type: "page", ref: "f1" })],
          })}
          readOnly={false}
          titleOf={() => undefined}
          actions={actions()}
          botActions={botActions()}
          stamp={stamp}
        />
      </CoworkProvider>
    );
    const { rerender } = render(at(0));
    await screen.findByRole("button", {
      name: "file.download name=before.txt",
    });
    pages.set("f1", fileOf({ name: "after.txt" }));
    rerender(at(1));
    expect(
      await screen.findByRole("button", {
        name: "file.download name=after.txt",
      }),
    ).toBeVisible();
  });

  it("shows one on its way here alone, and writes it once it is kept", async () => {
    const files = memoryFiles();
    const gate = held();
    const put = files.port.putPart;
    files.port.putPart = async (...args) => {
      await gate.promise;
      await put(...args);
    };
    const keep = vi.fn();
    const { container } = mount(
      <Kept start={[p("a", "one"), p("b", "two")]} keep={keep} />,
      { files: files.port },
    );
    drop(container, note);
    const sending = await screen.findByRole("group", {
      name: "file.sending name=note.txt",
    });
    expect(keep).not.toHaveBeenCalled();
    expectTouchSized(sending);
    await act(async () => gate.release());
    await waitFor(() => expect(keep).toHaveBeenCalled());
    expect(written(keep)).toBe("one\n[note.txt](node:page-u1)\ntwo");
    expect(screen.queryByRole("group", { name: /file\.sending/ })).toBeNull();
    expect(
      await screen.findByRole("button", {
        name: "file.download name=note.txt",
      }),
    ).toBeVisible();
  });

  it("asks for files from the / menu and writes them after that line", async () => {
    const { port } = memoryFiles();
    const keep = vi.fn();
    const { container } = mount(
      <Kept start={[p("a", ""), p("b", "two")]} keep={keep} />,
      { files: port },
    );
    const chooser =
      container.querySelector<HTMLInputElement>('input[type="file"]')!;
    const opened = vi.spyOn(chooser, "click");
    const el = line();
    el.focus();
    el.textContent = "/";
    caretAt(el, 1);
    fireEvent.input(el);
    await userEvent.click(
      await screen.findByRole("option", { name: "block.file" }),
    );
    expect(opened).toHaveBeenCalled();
    fireEvent.change(chooser, { target: { files: [note] } });
    await waitFor(() =>
      expect(written(keep)).toBe("[note.txt](node:page-u1)\ntwo"),
    );
  });

  it("writes several in the order they were chosen", async () => {
    const { port } = memoryFiles();
    const keep = vi.fn();
    const { container } = mount(
      <Kept start={[p("a", "one"), p("b", "two")]} keep={keep} />,
      { files: port },
    );
    drop(
      container,
      note,
      new File(["y"], "two.txt"),
      new File(["z"], "three.txt"),
    );
    await waitFor(() => expect(keep).toHaveBeenCalledTimes(3));
    expect(written(keep)).toBe(
      "one\n[note.txt](node:page-u1)\n[two.txt](node:page-u2)\n[three.txt](node:page-u3)\ntwo",
    );
  });

  it("writes those kept while the person was away as they come back", async () => {
    const { port } = memoryFiles();
    const keep = vi.fn();
    const start = [p("a", "one"), p("b", "two")];
    const away = mount(<Kept start={start} keep={keep} />, { files: port });
    drop(away.container, note, new File(["y"], "two.txt"));
    away.unmount();
    await waitFor(() =>
      expect(
        uploadsOf(port)
          .list()
          .map((s) => s.state),
      ).toEqual(["done", "done"]),
    );
    expect(keep).not.toHaveBeenCalled();
    mount(<Kept start={start} keep={keep} />, { files: port });
    await waitFor(() => expect(keep).toHaveBeenCalled());
    expect(written(keep)).toBe(
      "one\n[note.txt](node:page-u1)\n[two.txt](node:page-u2)\ntwo",
    );
    expect(uploadsOf(port).list()).toEqual([]);
  });

  it("takes the place of the empty line it was put on", async () => {
    const { port } = memoryFiles();
    const keep = vi.fn();
    const { container } = mount(<Kept start={[p("a", "")]} keep={keep} />, {
      files: port,
    });
    drop(container, note);
    await waitFor(() => expect(keep).toHaveBeenCalled());
    expect(written(keep)).toBe("[note.txt](node:page-u1)");
  });

  it("shows why one was not taken, and what deleted files will give back", async () => {
    const { port } = memoryFiles();
    port.startUpload = async () => {
      throw refusal("cowork.files_full", { left: 2048, returning: 1 });
    };
    const { a, container } = body([p("a", "one")], { env: { files: port } });
    drop(container, note);
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "file.full left=2 KB file.returning",
    );
    expect(screen.getByRole("button", { name: "file.retry" })).toBeVisible();
    await userEvent.click(screen.getByRole("button", { name: "file.cancel" }));
    await waitFor(() => expect(screen.queryByRole("alert")).toBeNull());
    expect(a.setBlocks).not.toHaveBeenCalled();
  });

  it("takes none where the page is read-only", () => {
    const { port } = memoryFiles();
    const start = vi.spyOn(port, "startUpload");
    const { container } = body([p("a", "one")], {
      readOnly: true,
      env: { files: port },
    });
    drop(container, note);
    expect(screen.queryByRole("group", { name: /file\.sending/ })).toBeNull();
    expect(start).not.toHaveBeenCalled();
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

describe("an app that cannot keep a file", () => {
  const file = new File(["x"], "note.txt", { type: "text/plain" });

  it("takes none that is dropped, and does not let the browser open it", () => {
    const { a, container } = body([p("a", "one")]);
    const row = container.querySelector("[data-block=a]")!;
    const kept = fireEvent.drop(row, {
      dataTransfer: { files: [file], types: ["Files"] },
    });
    expect(kept).toBe(false);
    expect(a.setBlocks).not.toHaveBeenCalled();
    expect(screen.getByRole("status")).toHaveTextContent("noFiles");
  });

  it("lets the drop be told, which a refused drag never is", () => {
    const { container } = body([p("a", "one")]);
    const dataTransfer = { types: ["Files"], dropEffect: "" };
    fireEvent.dragOver(container.querySelector("[data-block=a]")!, {
      dataTransfer,
    });
    expect(dataTransfer.dropEffect).toBe("copy");
  });

  it("says so for a file pasted alone, and stops saying it", () => {
    vi.useFakeTimers();
    try {
      const { a } = body([p("a", "one")]);
      fireEvent.paste(line(), {
        clipboardData: { types: [], files: [file], getData: () => "" },
      });
      expect(screen.getByRole("status")).toHaveTextContent("noFiles");
      expect(a.setBlocks).not.toHaveBeenCalled();
      act(() => vi.advanceTimersByTime(10_000));
      expect(screen.queryByRole("status")).toBeNull();
    } finally {
      vi.useRealTimers();
    }
  });

  it("says so for a file let go on the page beside the lines", () => {
    mount(
      <div data-page-area>
        <p>beside</p>
        <Blocks
          page={makePage("p", { blocks: [p("a", "one")] })}
          readOnly={false}
          titleOf={() => undefined}
          actions={actions()}
          botActions={botActions()}
        />
      </div>,
    );
    const kept = fireEvent.drop(screen.getByText("beside"), {
      dataTransfer: { files: [file], types: ["Files"] },
    });
    expect(kept).toBe(false);
    expect(screen.getByRole("status")).toHaveTextContent("noFiles");
  });

  it("takes the words pasted beside a file, and not the file", () => {
    const exec = vi.fn(() => true);
    document.execCommand = exec as unknown as typeof document.execCommand;
    const { a } = body([p("a", "one")]);
    fireEvent.paste(line(), {
      clipboardData: { types: [], files: [file], getData: () => "words" },
    });
    expect(exec).toHaveBeenCalledWith("insertHTML", false, "words");
    expect(a.setBlocks).not.toHaveBeenCalled();
    expect(screen.queryByRole("status")).toBeNull();
  });
});

describe("a line the screens draw nothing for", () => {
  const hidden: Block = {
    id: "h",
    type: "hidden",
    text: "",
    by: "me",
    source: { markdown: "<!-- bot loa: x -->", place: 0 },
  };
  const sent = (a: BlocksActions) =>
    (a.setBlocks as ReturnType<typeof vi.fn>).mock.calls.at(-1)![0] as Block[];

  it("is not shown, and stays when the line below it joins the one above", () => {
    const { a, container } = body([p("a", "one"), hidden, p("b", "two")]);
    expect(container.querySelectorAll("[data-block]")).toHaveLength(2);
    const el = screen.getAllByRole("textbox", { name: "block.p" })[1];
    caretAt(el, 0);
    fireEvent.keyDown(el, { key: "Backspace" });
    expect(sent(a)).toEqual([p("a", "onetwo"), hidden]);
  });

  it("is passed over by a line that moves", async () => {
    const { a } = body([p("a", "one"), hidden, p("b", "two")]);
    const el = screen.getAllByRole("textbox", { name: "block.p" })[1];
    caretAt(el, 0);
    fireEvent.keyDown(el, { key: "ArrowUp", altKey: true });
    expect(sent(a)).toEqual([p("b", "two"), p("a", "one"), hidden]);
  });
});

describe("naming a page or a person in a line", () => {
  const find = {
    findPages: vi.fn(async (query: string) =>
      [{ id: "p-1", name: "Plan [v2]" }].filter((x) =>
        x.name.toLowerCase().includes(query.toLowerCase()),
      ),
    ),
    findPeople: vi.fn(async (query: string) =>
      [
        { id: "grn:user/minji", name: "Minji" },
        { id: "loa", name: "Loa" },
      ].filter((x) => x.name.toLowerCase().includes(query.toLowerCase())),
    ),
  };
  // A page that keeps what its lines say, as an app does.
  function Kept({
    first,
    seen,
  }: {
    first: Block[];
    seen: (b: Block[]) => void;
  }) {
    const [blocks, setBlocks] = useState(first);
    return (
      <Blocks
        page={makePage("pg", { blocks })}
        readOnly={false}
        titleOf={() => undefined}
        actions={actions({
          setBlocks: (next) => {
            setBlocks(next);
            seen(next);
          },
        })}
        botActions={botActions()}
      />
    );
  }
  const keep = (text: string, over: Partial<CoworkEnv> = { find }) => {
    const seen = vi.fn();
    mount(<Kept first={[p("a", text)]} seen={seen} />, over);
    return () => seen.mock.calls.at(-1)?.[0] as Block[];
  };
  const write = (text: string, caret = text.length) => {
    const el = line();
    el.focus();
    el.textContent = text;
    caretAt(el, caret);
    fireEvent.input(el);
    return el;
  };

  it("puts the person chosen after @ in the middle of a line as a chip, and keeps it as a reference", async () => {
    const said = keep("");
    const el = write("ask @m today", 6);
    expect(await screen.findByRole("option", { name: /Minji/ })).toBeVisible();
    fireEvent.keyDown(el, { key: "Enter" });
    expect(toMarkdown(said(), String)).toBe(
      "ask [@Minji](person:grn:user/minji) today",
    );
    expect(el.querySelector("[data-chip=person]")).toHaveTextContent("@Minji");
    expect(screen.queryByRole("listbox")).toBeNull();
  });

  it("takes the character still being composed into the chip that is pressed", async () => {
    const said = keep("");
    const el = write("@m");
    const minji = await screen.findByRole("option", { name: /Minji/ });
    fireEvent.compositionStart(el);
    write("@mi");
    fireEvent.click(minji);
    expect(toMarkdown(said(), String)).toBe("[@Minji](person:grn:user/minji) ");
    expect(screen.queryByRole("listbox")).toBeNull();
  });

  it("puts the page chosen after # as a chip that opens it, and not a heading", async () => {
    const said = keep("");
    write("see #pl");
    await userEvent.click(await screen.findByRole("option", { name: /Plan/ }));
    expect(toMarkdown(said(), String)).toBe("see [Plan v2](node:p-1) ");
    // The caret is after the chip and the space that follows it.
    const range = getSelection()!.getRangeAt(0);
    range.setStart(line(), 0);
    expect(range.toString()).toBe("see Plan v2 ");
  });

  it("chooses with the arrows and leaves the words on Escape", async () => {
    const said = keep("");
    const el = write("@");
    await screen.findAllByRole("option");
    fireEvent.keyDown(el, { key: "Escape" });
    expect(screen.queryByRole("listbox")).toBeNull();
    expect(said()[0].text).toBe("@");
    write("@ @");
    await screen.findAllByRole("option");
    fireEvent.keyDown(el, { key: "ArrowDown" });
    fireEvent.keyDown(el, { key: "Tab" });
    expect(toMarkdown(said(), String)).toBe("@ [@Loa](person:loa) ");
  });

  it("draws a reference kept in the middle of a line as a chip", () => {
    const [kept] = fromMarkdown(
      "a [Plan](node:p-1) b [@Loa](person:loa) c",
      "me",
    );
    body([kept]);
    const chips = line().querySelectorAll("[data-chip]");
    expect([...chips].map((c) => c.textContent)).toEqual(["Plan", "@Loa"]);
  });

  it("opens the page of a chip that is pressed", async () => {
    const [kept] = fromMarkdown("a [Plan](node:p-1) b", "me");
    const { a } = body([kept]);
    await userEvent.click(line().querySelector("[data-chip]")!);
    expect(a.go).toHaveBeenCalledWith("p-1");
  });

  it("asks nothing where the app finds nothing", () => {
    keep("", {});
    write("@m");
    expect(screen.queryByRole("listbox")).toBeNull();
  });
});

describe("a line of the app's own in the command menu", () => {
  it("runs it and takes the typed command out of the line", () => {
    const run = vi.fn();
    const a = actions();
    mount(
      <Blocks
        page={makePage("pg", { blocks: [p("a", "")] })}
        readOnly={false}
        titleOf={() => undefined}
        actions={a}
        botActions={botActions()}
        extras={[
          {
            id: "room",
            label: "New chat room",
            also: "",
            icon: () => null,
            group: "slash.links",
            run,
          } as unknown as SlashExtra,
        ]}
      />,
    );
    const el = line();
    for (const typed of ["/", "/New chat"]) {
      el.focus();
      el.textContent = typed;
      caretAt(el, typed.length);
      fireEvent.input(el);
    }
    fireEvent.click(screen.getByRole("option", { name: /New chat room/ }));
    expect(run).toHaveBeenCalledOnce();
    expect(line().textContent).toBe("");
  });
});

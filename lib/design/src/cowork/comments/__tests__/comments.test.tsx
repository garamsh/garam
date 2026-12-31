import {
  act,
  fireEvent,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { createRef } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import {
  byId,
  expectTouchSized,
  layersIn,
  makePage,
  mount,
} from "../../../testing/cowork";
import {
  commentEnv,
  makeComment,
  makeThread,
  minji,
  refused,
} from "../../../testing/cowork-comments";
import { taskEnv } from "../../../testing/cowork-tasks";
import { Blocks } from "../../blocks/blocks";
import { offsetIn } from "../../editor/caret";
import { fromMarkdown, toMarkdown } from "../../editor/markdown";
import type { CoworkEnv } from "../../env/env";
import { PageView, type PageActions } from "../../page/page-view";
import { usePage } from "../../page/use-page";
import type { Block, Page, Role, Version } from "../../port/model";
import type { CoworkPort } from "../../port/port";
import type { PageDoor } from "../use-page-comments";

const BODY = "Pay **on time**, every month.\nThen rest.";
const md = (blocks: Block[]) => toMarkdown(blocks, () => "untitled");

// A page as an app holds it: what is written on it makes a version.
function pagePort(id: string, markdown: string, role: Role | null) {
  let page = makePage(id, { blocks: fromMarkdown(markdown, "me") });
  let live: (page: Page) => void = () => {};
  const port = {
    getPage: vi.fn(async () => page),
    roleOn: vi.fn(async () => role),
    listShares: vi.fn(async () => []),
    openLive: vi.fn((_: string, on: (page: Page) => void) => {
      live = on;
      return { close: () => {} };
    }),
    changePage: vi.fn(async (_: string, change: Partial<Page>) => {
      page = { ...page, ...change, version: page.version + 1 };
      return page;
    }),
  };
  return {
    port: port as unknown as CoworkPort,
    calls: port,
    now: () => page,
    // Someone else changes the page, and those who have it open see it.
    other: (change: Partial<Page>, told = true) => {
      page = { ...page, version: page.version + 1, ...change };
      if (told) act(() => live(page));
    },
  };
}

function Screen({
  port,
  id,
  openAt,
  makesTasks,
  preview,
}: {
  port: CoworkPort;
  id: string;
  preview?: boolean;
  openAt?: PageDoor["openAt"];
  makesTasks?: boolean;
}) {
  const held = usePage(port, id);
  if (!held.page) return null;
  const { page } = held;
  const none = vi.fn();
  // The same lines as they stood before.
  const old: Version = { ...page, at: 1, authors: ["me"] };
  return (
    <PageView
      page={page}
      pages={byId(page)}
      sheet={[]}
      role={held.role}
      owner="me"
      save={held.save}
      here={[]}
      chats={0}
      chatOpen={false}
      preview={preview ? old : null}
      closePreview={none}
      titleRef={createRef<HTMLDivElement>()}
      actions={
        { go: none, setBlocks: held.setBlocks } as unknown as PageActions
      }
      comments={{ saved: held.saved, reread: held.reread, openAt, makesTasks }}
      body={(blocks, readOnly) => (
        <Blocks
          page={{ ...page, blocks }}
          readOnly={readOnly}
          titleOf={() => undefined}
          actions={{
            go: none,
            setBlocks: held.setBlocks,
            setView: none,
            createPage: async () => "x",
            pickPage: none,
            focusTitle: none,
          }}
          botActions={{
            bots: [],
            ask: none,
            takeBack: none,
            taskStart: () => undefined,
          }}
        />
      )}
      inside={() => null}
    />
  );
}

let count = 0;
async function show(
  over: {
    role?: Role | null;
    body?: string;
    held?: Parameters<typeof commentEnv>[0];
    env?: Partial<CoworkEnv>;
    openAt?: PageDoor["openAt"];
    makesTasks?: boolean;
    preview?: boolean;
  } = {},
) {
  // Each page its own, since what is unsent outlives a window.
  const id = `page-${count++}`;
  const { role = "edit", body = BODY } = over;
  const page = pagePort(id, body, role);
  const comments = commentEnv({
    version: () => page.now().version,
    ...over.held,
  });
  const utils = mount(
    <Screen
      port={page.port}
      id={id}
      openAt={over.openAt}
      makesTasks={over.makesTasks}
      preview={over.preview}
    />,
    {
      comments,
      ...over.env,
    },
  );
  await screen.findByRole("button", { name: /comment\.all/ });
  await waitFor(() => expect(comments.port.listComments).toHaveBeenCalled());
  await act(async () => {});
  return { ...utils, id, page, comments: comments.port };
}

const lines = () => [
  ...document.querySelectorAll<HTMLElement>("[data-block] [data-marks]"),
];
const bubble = () => screen.getByRole("button", { name: /comment\.all/ });
const button = (name: string | RegExp) => screen.getByRole("button", { name });
const box = (name: string) => screen.getByRole("textbox", { name });
const shown = () => screen.queryByRole("dialog");
const marks = () =>
  [...document.querySelectorAll<HTMLElement>("[data-comment-mark]")].map(
    (m) => m.dataset.commentMark,
  );

function textPoint(line: HTMLElement, at: number): [Node, number] {
  const walker = document.createTreeWalker(line, NodeFilter.SHOW_TEXT);
  let left = at;
  while (walker.nextNode()) {
    const node = walker.currentNode as Text;
    if (left <= node.length) return [node, left];
    left -= node.length;
  }
  throw new Error("past the line");
}
// Chooses words of a line as they are drawn.
function choose(words: string) {
  const line = lines().find((l) => l.textContent.includes(words))!;
  const from = line.textContent.indexOf(words);
  const range = document.createRange();
  range.setStart(...textPoint(line, from));
  range.setEnd(...textPoint(line, from + words.length));
  getSelection()!.removeAllRanges();
  getSelection()!.addRange(range);
  act(() => {
    document.dispatchEvent(new Event("selectionchange"));
  });
}
// Presses the page over the character `at` of the first line.
const pressAt = async (at: number) => {
  getSelection()!.removeAllRanges();
  await act(async () => {
    fireEvent.click(lines()[0], { clientX: at * 10 + 5, clientY: 5 });
  });
};
const write = (el: HTMLElement, text: string) => {
  el.textContent = text;
  fireEvent.input(el);
};
const type = async (name: string, text: string) => {
  const el = box(name);
  write(el, text);
  await userEvent.click(button("comment.send"));
};
const place = (quote: string, start?: number) => ({
  quote,
  ...(start !== undefined && { start, end: start + quote.length }),
});
const at = (words: string) => place(words, BODY.indexOf(words));

beforeEach(() => {
  // jsdom lays nothing out: a character is 10 by 20 here, and a line
  // under another.
  const boxes = (range: Range) => {
    const node = range.startContainer;
    const el = node instanceof Element ? node : node.parentElement;
    const line = el?.closest<HTMLElement>("[data-marks]");
    if (!line || range.collapsed) return [];
    const from = offsetIn(line, range.startContainer, range.startOffset);
    const row = lines().indexOf(line);
    return [new DOMRect(from * 10, row * 20, range.toString().length * 10, 20)];
  };
  Range.prototype.getClientRects = function (this: Range) {
    return boxes(this) as unknown as ReturnType<Range["getClientRects"]>;
  };
  Range.prototype.getBoundingClientRect = function (this: Range) {
    return boxes(this)[0] ?? new DOMRect();
  };
});

describe("beginning a conversation on some words", () => {
  it("sends them as the Markdown holds them and leaves the page as it is", async () => {
    const { page, comments, id } = await show({ role: "comment" });
    const before = lines().map((l) => l.innerHTML);
    choose("Pay on");
    await userEvent.click(button(/comment\.make/));
    expect(box("comment.write")).toHaveFocus();
    await type("comment.write", "Which day?");
    expect(comments.addComment).toHaveBeenCalledWith(id, {
      body: "Which day?",
      place: { quote: "Pay **on", version: 1, at: 0 },
    });
    // The window goes on as the conversation, and the words are marked.
    expect(await screen.findByText("Which day?")).toBeVisible();
    expect(box("comment.reply")).toBeVisible();
    await waitFor(() => expect(marks()).toEqual(["made-1"]));
    expect(lines().map((l) => l.innerHTML)).toEqual(before);
    expect(page.calls.changePage).not.toHaveBeenCalled();
    expect(md(page.now().blocks)).toBe(BODY);
  });

  it("marks the words while it is begun, also as the first of its page", async () => {
    await show();
    choose("month");
    expect(marks()).toEqual([]);
    await userEvent.click(button(/comment\.make/));
    expect(marks()).toEqual([""]);
    await userEvent.keyboard("{Escape}");
    expect(marks()).toEqual([]);
  });

  it("is the one thing offered to someone who may comment and not write", async () => {
    await show({ role: "comment", env: { tasks: taskEnv() } });
    choose("every");
    expect(button(/comment\.make/)).toBeVisible();
    expect(screen.queryByRole("button", { name: "task.make" })).toBeNull();
  });

  it("stands beside making a task for someone who writes, and takes its key", async () => {
    await show({ env: { tasks: taskEnv() } });
    choose("every");
    expect(button("task.make")).toBeVisible();
    fireEvent.keyDown(lines()[0], {
      code: "KeyC",
      ctrlKey: true,
      altKey: true,
    });
    expect(
      await screen.findByRole("dialog", { name: "comment.make" }),
    ).toBeVisible();
  });

  it("is not offered to someone who may only view, who still reads what was said", async () => {
    await show({
      role: "view",
      held: {
        threads: [makeThread("t", "Late again", { place: at("month") })],
      },
    });
    choose("every");
    expect(screen.queryByRole("button", { name: /comment\.make/ })).toBeNull();
    await userEvent.click(bubble());
    expect(screen.queryByRole("textbox", { name: /comment/ })).toBeNull();
    await userEvent.click(
      await screen.findByRole("button", { name: /Late again/ }),
    );
    expect(within(shown()!).getByText("Late again")).toBeVisible();
    for (const name of [/resolve/, /comment\.actions/])
      expect(screen.queryByRole("button", { name })).toBeNull();
    expect(screen.queryByRole("textbox", { name: /comment/ })).toBeNull();
  });

  it("takes words over two lines where the page is only read", async () => {
    const { comments } = await show({ role: "comment" });
    const range = document.createRange();
    range.setStart(...textPoint(lines()[0], 12));
    range.setEnd(...textPoint(lines()[1], 4));
    getSelection()!.removeAllRanges();
    getSelection()!.addRange(range);
    act(() => void document.dispatchEvent(new Event("selectionchange")));
    await userEvent.click(button(/comment\.make/));
    await type("comment.write", "both");
    expect(comments.addComment.mock.lastCall![1].place?.quote).toBe(
      " every month.\nThen",
    );
  });

  it("waits for what was just typed to be kept, and names that version", async () => {
    const { page, comments } = await show();
    let answer = () => {};
    page.calls.changePage.mockImplementationOnce(async (_, change) => {
      await new Promise<void>((done) => (answer = done));
      page.other(change, false);
      return page.now();
    });
    write(lines()[1], "Then we rest.");
    choose("we rest");
    await userEvent.click(button(/comment\.make/));
    await type("comment.write", "Do we?");
    expect(comments.addComment).not.toHaveBeenCalled();
    await act(async () => answer());
    await waitFor(() => expect(comments.addComment).toHaveBeenCalled());
    const body = md(page.now().blocks);
    expect(comments.addComment.mock.lastCall![1].place).toEqual({
      quote: "we rest",
      version: 2,
      at: body.indexOf("we rest"),
    });
  });

  it("reads the page again where the words are gone, and keeps what was written", async () => {
    const { page, comments } = await show();
    choose("month");
    await userEvent.click(button(/comment\.make/));
    page.other({ blocks: fromMarkdown("Pay every week.", "minji") }, false);
    comments.addComment.mockRejectedValueOnce(
      refused(409, "cowork.place_gone"),
    );
    await type("comment.write", "Why monthly?");
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "comment.wordsGone",
    );
    await waitFor(() =>
      expect(lines()[0]).toHaveTextContent("Pay every week."),
    );
    expect(box("comment.write")).toHaveTextContent("Why monthly?");
    // Other words chosen, it is there to send.
    await userEvent.keyboard("{Escape}");
    choose("week");
    await userEvent.click(button(/comment\.make/));
    expect(box("comment.write")).toHaveTextContent("Why monthly?");
    await userEvent.click(button("comment.send"));
    expect(comments.addComment.mock.lastCall![1].place).toMatchObject({
      quote: "week",
      version: 2,
    });
  });

  it("does not send more words than a conversation holds", async () => {
    const { comments } = await show({ body: "가".repeat(2001) });
    choose("가".repeat(2001));
    await userEvent.click(button(/comment\.make/));
    await type("comment.write", "long");
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "comment.wordsLong",
    );
    expect(comments.addComment).not.toHaveBeenCalled();
  });

  it("names whoever it mentions that cannot read the page", async () => {
    const { comments } = await show();
    comments.addComment.mockImplementationOnce(async (_, draft) => ({
      ...makeComment("m", draft.body),
      unreached: ["grn:bora"],
    }));
    await userEvent.click(bubble());
    const el = box("comment.write");
    el.innerHTML =
      'ask <span data-chip="person" data-id="grn:bora" contenteditable="false">@Bora</span>';
    fireEvent.input(el);
    await userEvent.click(button("comment.send"));
    expect(comments.addComment.mock.lastCall![1].body).toBe(
      "ask [@Bora](person:grn:bora)",
    );
    expect(await screen.findByText("comment.unreached Bora")).toBeVisible();
  });
});

describe("the marks of the open conversations", () => {
  it("open the one that starts nearest before the press", async () => {
    await show({
      held: {
        threads: [
          makeThread("wide", "On all of it", {
            place: at("Pay **on time**, every"),
          }),
          makeThread("near", "On the end", { place: at("time**, every") }),
        ],
      },
    });
    await waitFor(() => expect(marks().sort()).toEqual(["near", "wide"]));
    await pressAt(9);
    expect(await within(shown()!).findByText("On the end")).toBeVisible();
    await userEvent.keyboard("{Escape}");
    await pressAt(1);
    expect(await within(shown()!).findByText("On all of it")).toBeVisible();
    await userEvent.keyboard("{Escape}");
    await pressAt(25);
    expect(shown()).toBeNull();
  });

  it("follow their words while the page is written on", async () => {
    await show({
      held: { threads: [makeThread("t", "x", { place: at("every") })] },
    });
    await waitFor(() => expect(marks()).toEqual(["t"]));
    const left = () =>
      document.querySelector<HTMLElement>("[data-comment-mark]")!.style.left;
    expect(left()).toBe("130px");
    const first = lines()[0].firstChild as Text;
    first.insertData(0, "So: ");
    fireEvent.input(lines()[0]);
    expect(left()).toBe("170px");
  });

  it("are none where the words are gone, and the list holds the quote", async () => {
    await show({
      held: {
        threads: [makeThread("t", "Where?", { place: place("lost words") })],
      },
    });
    expect(bubble()).toHaveTextContent("1");
    expect(marks()).toEqual([]);
    await userEvent.click(bubble());
    const gone = screen.getByRole("region", { name: "comment.gone" });
    expect(gone).toHaveTextContent("lost words");
    await userEvent.click(within(gone).getByRole("button"));
    expect(await screen.findByText("Where?")).toBeVisible();
    expect(shown()).toHaveTextContent("lost words");
  });

  it("are none over an old version, whose words take no comment", async () => {
    await show({
      held: { threads: [makeThread("t", "x", { place: at("every") })] },
      preview: true,
    });
    await waitFor(() => expect(bubble()).toHaveTextContent("1"));
    choose("month");
    expect(screen.queryByRole("button", { name: /comment\.make/ })).toBeNull();
    expect(marks()).toEqual([]);
  });

  it("go when it is resolved also while the page is still being kept", async () => {
    const { page } = await show({
      held: { threads: [makeThread("t", "Done?", { place: at("every") })] },
    });
    await waitFor(() => expect(marks()).toEqual(["t"]));
    page.calls.changePage.mockImplementation(() => new Promise(() => {}));
    write(lines()[1], "Then more.");
    await pressAt(14);
    await userEvent.click(button("comment.resolve"));
    await waitFor(() => expect(marks()).toEqual([]));
  });

  it("go when it is resolved and come back when it is opened again", async () => {
    await show({
      held: { threads: [makeThread("t", "Done?", { place: at("every") })] },
    });
    await waitFor(() => expect(marks()).toEqual(["t"]));
    await pressAt(14);
    await userEvent.click(button("comment.resolve"));
    await waitFor(() => expect(marks()).toEqual([]));
    expect(await screen.findByText(/comment\.resolvedBy Me/)).toBeVisible();
    expect(screen.queryByRole("textbox", { name: "comment.reply" })).toBeNull();
    await userEvent.keyboard("{Escape}");
    await userEvent.click(bubble());
    const resolved = await screen.findByRole("region", {
      name: "comment.resolvedOnes",
    });
    await userEvent.click(
      within(resolved).getByRole("button", { name: /Done/ }),
    );
    await userEvent.click(
      await screen.findByRole("button", { name: "comment.reopen" }),
    );
    await waitFor(() => expect(marks()).toEqual(["t"]));
  });
});

describe("a conversation", () => {
  const two = () => ({
    threads: [makeThread("t", "First words", { place: at("every") })],
    replies: [
      makeComment("r", "Mine", {
        thread: "t",
        by: { ...minji, id: "me", name: "Me" },
      }),
    ],
  });
  const open = async () => {
    await waitFor(() => expect(marks()).toEqual(["t"]));
    await pressAt(14);
    await within(shown()!).findByText("Mine");
  };

  it.each([
    ["one comment", 1, "comment.countOne 1"],
    ["more", 2, "comment.count 2"],
  ])("heads %s in the words for that many", async (_, many, said) => {
    const held = two();
    if (many === 1) held.replies = [];
    await show({ held });
    await waitFor(() => expect(marks()).toEqual(["t"]));
    await pressAt(14);

    expect(await within(shown()!).findByText(said)).toBeVisible();
  });

  it("says whom an errand's bot wrote a comment for", async () => {
    const held = two();
    held.replies[0] = {
      ...held.replies[0],
      by: {
        id: "haru",
        name: "Haru",
        bot: true,
        look: { color: "teal", head: "cap" },
      },
      for: { id: "sam", name: "Sam", bot: false },
    };
    await show({ held });
    await open();
    expect(
      within(shown()!).getByText(/^errand\.wrote bot=Haru .*owner=Sam /),
    ).toBeVisible();
    expect(layersIn(shown()!)).toEqual(["body-teal", "head-cap"]);
  });

  it("is answered, and offers changing one's own words alone", async () => {
    const { comments, id } = await show({ held: two() });
    await open();
    expect(
      screen.queryByRole("button", { name: "comment.actions Minji" }),
    ).toBeNull();
    await userEvent.click(button("comment.actions Me"));
    await userEvent.click(
      screen.getByRole("menuitem", { name: "comment.edit" }),
    );
    const change = box("comment.edit");
    expect(change).toHaveTextContent("Mine");
    write(change, "Mine, better");
    await userEvent.click(button("comment.keep"));
    expect(comments.changeComment).toHaveBeenCalledWith(
      id,
      "r",
      "Mine, better",
    );
    expect(await screen.findByText("Mine, better")).toBeVisible();
    // The change is over, also for a window opened again.
    await userEvent.keyboard("{Escape}");
    await pressAt(14);
    expect(await screen.findByText("Mine, better")).toBeVisible();
    expect(shown()).toHaveTextContent("comment.edited");
    write(box("comment.reply"), "And so");
    fireEvent.keyDown(box("comment.reply"), { key: "Enter" });
    await waitFor(() =>
      expect(comments.addComment).toHaveBeenCalledWith(id, {
        body: "And so",
        thread: "t",
      }),
    );
    expect(await screen.findByText("And so")).toBeVisible();
    await waitFor(() => expect(box("comment.reply")).toHaveTextContent(""));
  });

  it("lets whoever manages the page delete another's, asked once more", async () => {
    const { comments, id } = await show({ role: "manage", held: two() });
    await open();
    await userEvent.click(button("comment.actions Minji"));
    expect(screen.queryByRole("menuitem", { name: "comment.edit" })).toBeNull();
    await userEvent.click(
      screen.getByRole("menuitem", { name: "comment.delete" }),
    );
    expect(comments.deleteComment).not.toHaveBeenCalled();
    await userEvent.click(button("comment.delete"));
    expect(comments.deleteComment).toHaveBeenCalledWith(id, "t");
    expect(await screen.findByText("comment.notFound")).toBeVisible();
  });

  it("keeps a reply that was refused, and says why", async () => {
    const { comments } = await show({ held: two() });
    await open();
    comments.addComment.mockRejectedValueOnce(refused(403));
    await type("comment.reply", "Still here");
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "comment.failed.denied",
    );
    expect(box("comment.reply")).toHaveTextContent("Still here");
  });

  it("is answered once, also from a window opened again while the reply is on its way", async () => {
    const { comments } = await show({ held: two() });
    await open();
    const add = comments.addComment.getMockImplementation()!;
    let answer = () => {};
    comments.addComment.mockImplementation(async (...sent) => {
      await new Promise<void>((done) => (answer = done));
      return add(...sent);
    });
    write(box("comment.reply"), "And so");
    fireEvent.keyDown(box("comment.reply"), { key: "Enter" });
    await userEvent.keyboard("{Escape}");
    await pressAt(14);
    await within(shown()!).findByText("Mine");
    expect(button("comment.send")).toBeDisabled();
    fireEvent.keyDown(box("comment.reply"), { key: "Enter" });
    expect(comments.addComment).toHaveBeenCalledTimes(1);
    await act(async () => answer());
    // What was sent is not in the box of either window.
    await waitFor(() => expect(box("comment.reply")).toHaveTextContent(""));
  });

  it("keeps what is written on while a reply is on its way", async () => {
    const { comments } = await show({ held: two() });
    await open();
    const add = comments.addComment.getMockImplementation()!;
    let answer = () => {};
    comments.addComment.mockImplementation(async (...sent) => {
      await new Promise<void>((done) => (answer = done));
      return add(...sent);
    });
    write(box("comment.reply"), "And so");
    fireEvent.keyDown(box("comment.reply"), { key: "Enter" });
    write(box("comment.reply"), "And so on");
    await act(async () => answer());
    expect(box("comment.reply")).toHaveTextContent("And so on");
    await waitFor(() => expect(button("comment.send")).toBeEnabled());
  });

  it("says a reply could not be kept on this device", async () => {
    const { comments } = await show({ held: two() });
    await open();
    comments.keepReply.mockRejectedValue(new Error("full"));
    write(box("comment.reply"), "And so");
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "comment.unkept",
    );
  });

  it("is read again when its revision moves, with the reply left as it is", async () => {
    const { page, comments } = await show({ held: two() });
    await open();
    write(box("comment.reply"), "half a rep");
    await comments.addComment("p", { body: "From elsewhere", thread: "t" });
    page.other({ version: 1, commentsState: { open: 1, revision: 2 } });
    expect(await screen.findByText("From elsewhere")).toBeVisible();
    expect(box("comment.reply")).toHaveTextContent("half a rep");
  });

  it("and the page are written side by side, and a character being composed is left alone", async () => {
    const { page } = await show({ held: two() });
    await open();
    write(box("comment.reply"), "reply");
    const line = lines()[1];
    const node = line.firstChild as Text;
    act(() => line.focus());
    fireEvent.compositionStart(line);
    node.appendData("ㅎ");
    fireEvent.input(line);
    // The list comes back while the character is unfinished.
    page.other({ version: 1, commentsState: { open: 1, revision: 5 } });
    await act(() => new Promise((done) => setTimeout(done, 450)));
    expect(line.firstChild).toBe(node);
    expect(node.data).toBe("Then rest.ㅎ");
    node.replaceData(node.length - 1, 1, "하");
    fireEvent.input(line);
    fireEvent.compositionEnd(line);
    await waitFor(() => expect(md(page.now().blocks)).toBe(BODY + "하"));
    expect(shown()).toBeVisible();
    expect(box("comment.reply")).toHaveTextContent("reply");
  });

  it("becomes a task that names the comment, under its words", async () => {
    const tasks = taskEnv();
    const { id } = await show({ held: two(), env: { tasks } });
    await open();
    await userEvent.click(button("comment.makeTask"));
    expect(
      await screen.findByRole("dialog", { name: "task.new" }),
    ).toBeVisible();
    expect(box("task.title")).toHaveValue("First words");
    await userEvent.click(button("task.send"));
    expect(tasks.port.createTask).toHaveBeenCalledWith(
      expect.objectContaining({
        origin: `comment/${id}/t`,
        title: "First words",
      }),
    );
  });

  it("offers no task on a page whose comments make none", async () => {
    await show({
      held: two(),
      env: { tasks: taskEnv() },
      makesTasks: false,
    });
    await open();
    expect(
      screen.queryByRole("button", { name: "comment.makeTask" }),
    ).toBeNull();
  });

  it("leaves what was being written to read and copy where it was deleted", async () => {
    const user = userEvent.setup();
    const { comments } = await show({ held: two() });
    await open();
    write(box("comment.reply"), "My answer");
    await comments.deleteComment("", "t");
    comments.addComment.mockRejectedValue(refused(404));
    fireEvent.keyDown(box("comment.reply"), { key: "Enter" });
    expect(await screen.findByText("comment.notFound")).toBeVisible();
    const mine = box("comment.unsent");
    expect(mine).toHaveValue("My answer");
    expect(mine).toHaveAttribute("readonly");
    await user.click(button("comment.copy"));
    expect(await navigator.clipboard.readText()).toBe("My answer");
    await user.click(button("comment.discard"));
    expect(
      screen.queryByRole("textbox", { name: "comment.unsent" }),
    ).toBeNull();
  });

  it("leaves it in the list too, where it was deleted while its window was closed", async () => {
    const user = userEvent.setup();
    const { comments, id } = await show({ held: two() });
    await open();
    write(box("comment.reply"), "My answer");
    await userEvent.keyboard("{Escape}");
    await userEvent.click(bubble());
    await within(shown()!).findByRole("button", { name: /First words/ });
    await act(async () => {});
    // It is there to be answered still.
    expect(
      screen.queryByRole("textbox", { name: "comment.unsent" }),
    ).toBeNull();
    await userEvent.keyboard("{Escape}");
    await comments.deleteComment("", "t");
    fireEvent.focus(window);
    await waitFor(() => expect(marks()).toEqual([]));
    await userEvent.click(bubble());
    expect(
      await screen.findByRole("textbox", { name: "comment.unsent" }),
    ).toHaveValue("My answer");
    await user.click(button("comment.copy"));
    expect(await navigator.clipboard.readText()).toBe("My answer");
    await user.click(button("comment.discard"));
    expect(
      screen.queryByRole("textbox", { name: "comment.unsent" }),
    ).toBeNull();
    expect(comments.dropReply).toHaveBeenCalledWith("me team reply/t");
    expect(comments.dropReply).toHaveBeenCalledWith(`me team replies/${id}`);
  });

  it("leaves in the list what the app kept of a conversation deleted since", async () => {
    const { id } = await show({
      held: {
        kept: (about) =>
          about.includes("replies/")
            ? "gone"
            : about.endsWith("reply/gone")
              ? "From before"
              : "",
      },
    });
    expect(id).toBeTruthy();
    await userEvent.click(bubble());
    expect(
      await screen.findByRole("textbox", { name: "comment.unsent" }),
    ).toHaveValue("From before");
  });

  it("says it is on this device alone, in the list and in itself", async () => {
    await show({
      held: {
        threads: [
          makeThread("t", "Mine alone", {
            place: at("every"),
            unshared: true,
          }),
          makeThread("u", "For all", {}),
        ],
      },
    });
    await userEvent.click(bubble());
    expect(
      await screen.findByRole("button", { name: /Mine alone/ }),
    ).toHaveTextContent("comment.unshared");
    expect(button(/For all/)).not.toHaveTextContent("comment.unshared");
    await userEvent.click(button(/Mine alone/));
    expect(
      await within(shown()!).findByText(/comment\.count.*comment\.unshared/),
    ).toBeVisible();
  });

  it("offers no task to someone who cannot write its line", async () => {
    await show({ role: "comment", held: two(), env: { tasks: taskEnv() } });
    await open();
    expect(
      screen.queryByRole("button", { name: "comment.makeTask" }),
    ).toBeNull();
  });

  it("opens with the page where a notice names a reply in it", async () => {
    await show({ held: two(), openAt: { comment: "r" } });
    expect(await screen.findByText("Mine")).toBeVisible();
    expect(within(shown()!).getByText("First words")).toBeVisible();
  });

  it("says a comment that is there no more is not", async () => {
    await show({ openAt: { comment: "none" } });
    expect(await screen.findByText("comment.notFound")).toBeVisible();
  });
});

describe("the list behind the bubble", () => {
  it("has each kind apart, in the order of their words, and is used from the keyboard", async () => {
    const { comments, id } = await show({
      held: {
        threads: [
          makeThread("b", "Second", { place: at("month") }),
          makeThread("w", "Whole page"),
          makeThread("a", "First", { place: at("every") }),
        ],
      },
    });
    expect(bubble()).toHaveTextContent("3");
    act(() => bubble().focus());
    await userEvent.keyboard("{Enter}");
    const rows = within(shown()!)
      .getAllByRole("listitem")
      .map((r) => /First|Second|Whole/.exec(r.textContent)![0]);
    expect(rows).toEqual(["First", "Second", "Whole"]);
    expect(
      screen.getByRole("region", { name: "comment.onPage" }),
    ).toHaveTextContent("Whole page");
    expectTouchSized(shown()!);
    await type("comment.write", "About it all");
    expect(comments.addComment).toHaveBeenCalledWith(id, {
      body: "About it all",
    });
    expect(
      await screen.findByRole("button", { name: /About it all/ }),
    ).toBeVisible();
    act(() => button(/First/).focus());
    await userEvent.keyboard("{Enter}");
    expect(
      await screen.findByRole("textbox", { name: "comment.reply" }),
    ).toHaveFocus();
    await userEvent.keyboard("{Escape}");
    expect(shown()).toBeNull();
    await waitFor(() => expect(bubble()).toHaveFocus());
  });

  it("says it could not be read, and reads it again", async () => {
    const { comments } = await show();
    comments.listComments.mockRejectedValue(new TypeError("offline"));
    await userEvent.click(bubble());
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "comment.unread",
    );
    comments.listComments.mockResolvedValue({
      threads: [makeThread("t", "Back")],
      comments: [],
      version: 1,
      revision: 3,
    });
    await userEvent.click(button("fault.again"));
    expect(
      (await screen.findAllByRole("button", { name: /Back/ }))[0],
    ).toBeVisible();
  });
});

describe("the box a comment is written in", () => {
  const find = {
    findPeople: async () => [{ id: "grn:minji", name: "Minji" }],
  };
  const typeAt = (text: string) => {
    const el = box("comment.write");
    el.textContent = text;
    const range = document.createRange();
    range.setStart(el.firstChild!, text.length);
    getSelection()!.removeAllRanges();
    getSelection()!.addRange(range);
    fireEvent.input(el);
    return el;
  };

  it("offers people for @, and Escape closes the offer before the window", async () => {
    const { comments } = await show({ env: { find } });
    await userEvent.click(bubble());
    const el = typeAt("@Mi");
    await screen.findByRole("option", { name: /Minji/ });
    fireEvent.keyDown(el, { key: "Escape" });
    expect(screen.queryByRole("option")).toBeNull();
    expect(shown()).toBeVisible();
    typeAt("@");
    typeAt("hey @Min");
    await screen.findByRole("option", { name: /Minji/ });
    fireEvent.keyDown(el, { key: "Enter" });
    expect(comments.addComment).not.toHaveBeenCalled();
    fireEvent.keyDown(el, { key: "Enter" });
    await waitFor(() =>
      expect(comments.addComment.mock.lastCall?.[1].body).toBe(
        "hey [@Minji](person:grn:minji)",
      ),
    );
  });

  it("does not send on the Enter that ends a character", async () => {
    const { comments } = await show();
    await userEvent.click(bubble());
    const el = typeAt("하");
    fireEvent.keyDown(el, { key: "Enter", keyCode: 229 });
    fireEvent.keyDown(el, { key: "Enter", isComposing: true });
    fireEvent.keyDown(el, { key: "Enter", shiftKey: true });
    expect(comments.addComment).not.toHaveBeenCalled();
  });

  it("does not send more than a comment holds, and says so", async () => {
    const { comments } = await show();
    await userEvent.click(bubble());
    const el = typeAt("가".repeat(2731));
    expect(screen.getByRole("alert")).toHaveTextContent("comment.tooLong");
    fireEvent.keyDown(el, { key: "Enter" });
    expect(comments.addComment).not.toHaveBeenCalled();
  });

  it("keeps what is written with the app, by the page it is about", async () => {
    const { comments, id } = await show();
    await userEvent.click(bubble());
    typeAt("later");
    expect(comments.keepReply).toHaveBeenLastCalledWith(
      `me team page/${id}`,
      "later",
    );
    await userEvent.click(lines()[1]);
    expect(shown()).toBeNull();
    await userEvent.click(bubble());
    expect(box("comment.write")).toHaveTextContent("later");
  });
});

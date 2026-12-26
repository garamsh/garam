import { act, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { block } from "../blocks";
import { safeHref } from "../caret";
import { composing } from "../composing";
import { FormatBubble } from "../format-bubble";
import { fromMarkdown, toMarkdown } from "../markdown";

const t = (word: string) => word;
const none = () => [];

const select = (line: HTMLElement) => {
  const range = document.createRange();
  range.selectNodeContents(line);
  const sel = getSelection()!;
  sel.removeAllRanges();
  sel.addRange(range);
  act(() => {
    document.dispatchEvent(new Event("selectionchange"));
  });
};

function Marked() {
  return (
    <>
      <div
        role="textbox"
        aria-label="line"
        data-marks=""
        contentEditable
        suppressContentEditableWarning
      >
        some words
      </div>
      <div role="textbox" aria-label="title" contentEditable>
        a title
      </div>
      <FormatBubble t={t} findPages={none} />
    </>
  );
}

let exec: ReturnType<typeof vi.fn>;
beforeEach(() => {
  // jsdom lays nothing out, so a range has no box of its own.
  Range.prototype.getBoundingClientRect = () => new DOMRect(100, 50, 80, 20);
  exec = vi.fn(() => true);
  document.execCommand = exec as unknown as typeof document.execCommand;
});
afterEach(() => getSelection()?.removeAllRanges());

describe("marks", () => {
  it("shows the bubble over chosen words in a line and not otherwise", () => {
    render(<Marked />);
    expect(screen.queryByRole("toolbar")).toBeNull();
    select(screen.getByRole("textbox", { name: "line" }));
    expect(screen.getByRole("toolbar")).toBeInTheDocument();
    getSelection()!.removeAllRanges();
    act(() => {
      document.dispatchEvent(new Event("selectionchange"));
    });
    expect(screen.queryByRole("toolbar")).toBeNull();
  });

  it("offers no marks in a title, which carries none", () => {
    render(<Marked />);
    select(screen.getByRole("textbox", { name: "title" }));
    expect(screen.queryByRole("toolbar")).toBeNull();
  });

  it("is reached and left from the keyboard, with the words still chosen", () => {
    render(<Marked />);
    const line = screen.getByRole("textbox", { name: "line" });
    line.focus();
    select(line);
    fireEvent.keyDown(line, { key: "F10", altKey: true });
    const at = (name: string) => screen.getByRole("button", { name });
    expect(at("bold")).toHaveFocus();
    fireEvent.keyDown(at("bold"), { key: "ArrowRight" });
    expect(at("italic")).toHaveFocus();
    exec.mockImplementation(() => {
      expect(line).toHaveFocus();
      expect(getSelection()!.toString()).toBe("some words");
      return true;
    });
    fireEvent.click(at("italic"));
    expect(exec).toHaveBeenCalledWith("italic");
    fireEvent.keyDown(line, { key: "F10", altKey: true });
    fireEvent.keyDown(at("bold"), { key: "Escape" });
    expect(line).toHaveFocus();
    expect(getSelection()!.toString()).toBe("some words");
  });

  it("makes each mark with the browser's own command", () => {
    render(<Marked />);
    select(screen.getByRole("textbox", { name: "line" }));
    fireEvent.click(screen.getByRole("button", { name: "bold" }));
    fireEvent.click(screen.getByRole("button", { name: "italic" }));
    fireEvent.click(screen.getByRole("button", { name: "strike" }));
    expect(exec.mock.calls.map((c) => c[0])).toEqual([
      "bold",
      "italic",
      "strikeThrough",
    ]);
  });

  it("makes code by wrapping the words, escaped", () => {
    render(<Marked />);
    const line = screen.getByRole("textbox", { name: "line" });
    line.textContent = "a < b";
    select(line);
    fireEvent.click(screen.getByRole("button", { name: "code" }));
    expect(exec).toHaveBeenCalledWith(
      "insertHTML",
      false,
      "<code>a &lt; b</code>",
    );
  });

  it("waits for a composing character before it follows the selection", () => {
    render(<Marked />);
    const line = screen.getByRole("textbox", { name: "line" });
    act(() => {
      document.body.dispatchEvent(
        new CompositionEvent("compositionstart", { bubbles: true }),
      );
    });
    expect(composing.on).toBe(true);
    select(line);
    expect(screen.queryByRole("toolbar")).toBeNull();
    act(() => {
      document.body.dispatchEvent(
        new CompositionEvent("compositionend", { bubbles: true }),
      );
    });
    expect(screen.getByRole("toolbar")).toBeInTheDocument();
  });

  it("makes a link to the first target on Enter and refuses a script", () => {
    render(
      <>
        <div role="textbox" aria-label="line" data-marks="" contentEditable>
          words
        </div>
        <FormatBubble
          t={t}
          findPages={(q) => (q === "pl" ? [{ id: "p-1", title: "Plan" }] : [])}
        />
      </>,
    );
    select(screen.getByRole("textbox", { name: "line" }));
    fireEvent.click(screen.getByRole("button", { name: "link.make" }));
    const field = screen.getByRole("textbox", { name: "link.where" });
    fireEvent.change(field, { target: { value: "pl" } });
    fireEvent.keyDown(field, { key: "Enter" });
    expect(exec).toHaveBeenCalledWith("createLink", false, "#/p/p-1");

    exec.mockClear();
    select(screen.getByRole("textbox", { name: "line" }));
    fireEvent.click(screen.getByRole("button", { name: "link.make" }));
    const again = screen.getByRole("textbox", { name: "link.where" });
    fireEvent.change(again, { target: { value: "javascript:alert(1)" } });
    fireEvent.keyDown(again, { key: "Enter" });
    expect(exec).not.toHaveBeenCalledWith(
      "createLink",
      false,
      expect.anything(),
    );
  });
});

describe("marks in a page's Markdown", () => {
  const title = (id: string) => id;

  it("writes each mark and reads it back", () => {
    const line = block(
      "p",
      "me",
      "<b>bold</b> <i>it</i> <s>gone</s> <code>x</code>",
    );
    const md = toMarkdown([line], title);
    expect(md).toBe("**bold** _it_ ~~gone~~ `x`");
    expect(fromMarkdown(md, "me")[0].text).toBe(line.text);
  });

  it("keeps a link to a page and to the web, and drops any other", () => {
    expect(safeHref("#/p/p-1")).toBe(true);
    expect(safeHref("https://garam.sh/x")).toBe(true);
    expect(safeHref("mailto:a@b.c")).toBe(true);
    expect(safeHref("javascript:alert(1)")).toBe(false);
    const text = fromMarkdown(
      "[a](https://garam.sh) [b](javascript:x)",
      "me",
    )[0].text;
    expect(text).toContain('<a href="https://garam.sh">a</a>');
    expect(text).not.toContain('<a href="javascript');
  });

  it("escapes markup typed as text", () => {
    expect(fromMarkdown("<img src=x onerror=1>", "me")[0].text).toBe(
      "&lt;img src=x onerror=1&gt;",
    );
  });

  it("maps every kind of line both ways", () => {
    const md = [
      "# one",
      "## two",
      "### three",
      "- bullet",
      "1. first",
      "2. second",
      "- [ ] open",
      "- [x] done",
      "> quote",
      "---",
      "plain",
    ].join("\n");
    const blocks = fromMarkdown(md, "me");
    expect(blocks.map((b) => b.type)).toEqual([
      "h1",
      "h2",
      "h3",
      "bullet",
      "number",
      "number",
      "todo",
      "todo",
      "quote",
      "divider",
      "p",
    ]);
    expect(blocks[7].checked).toBe(true);
    expect(toMarkdown(blocks, title)).toBe(md);
  });

  it("records who wrote each line it makes", () => {
    expect(fromMarkdown("a\nb", "loa").map((b) => b.by)).toEqual([
      "loa",
      "loa",
    ]);
  });
});

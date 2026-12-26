import { act, fireEvent, screen } from "@testing-library/react";
import { useLayoutEffect, useRef, useState } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { makePage, mount } from "../../../testing/cowork";
import type { Block, Page } from "../../port/model";
import { Blocks, type BlocksActions } from "../blocks";
import { LINE_DRAG, TitleContext } from "../use-drag";

const line = (id: string, text: string, over: Partial<Block> = {}): Block => ({
  id,
  type: "p",
  text,
  by: "me",
  ...over,
});
const LINK = '<a href="https://example.com">link</a>';
const DOC: Block[] = [
  line("a", `alpha <b>bold</b> ${LINK} tail`),
  line("b", "bravo charlie delta"),
  line("c", "todo words", { type: "todo" }),
  line("e", "", { type: "table", rows: [["th"], ["td"]] }),
  line("h", "use <code>run code</code> here"),
];

let now: { title: string; blocks: Block[] };
let another: (id: string, text: string) => void;
let writes: number;

function Screen() {
  const [page, setPage] = useState<Page>(() =>
    makePage("pg", { title: "Title words", blocks: structuredClone(DOC) }),
  );
  useLayoutEffect(() => {
    now = { title: page.title, blocks: page.blocks };
    another = (id, text) =>
      setPage((was) => ({
        ...was,
        blocks: was.blocks.map((b) =>
          b.id === id ? { ...b, text, by: "other" } : b,
        ),
      }));
  });
  const title = useRef<HTMLDivElement>(null);
  const write = (change: Partial<Page>) => {
    writes++;
    setPage((was) => ({ ...was, ...change }));
  };
  const none = vi.fn();
  return (
    <div data-page-area>
      <div
        ref={title}
        role="textbox"
        aria-label="title"
        contentEditable="true"
        suppressContentEditableWarning
      >
        {page.title}
      </div>
      <TitleContext.Provider value={{ ref: title, write }}>
        <Blocks
          page={page}
          readOnly={false}
          titleOf={() => undefined}
          actions={
            {
              go: none,
              setBlocks: (blocks: Block[]) => write({ blocks }),
              setView: none,
              createPage: () => "made",
              pickPage: none,
              focusTitle: none,
            } satisfies BlocksActions
          }
          botActions={{
            bots: [],
            ask: none,
            takeBack: none,
            taskStart: () => undefined,
          }}
        />
      </TitleContext.Provider>
    </div>
  );
}

class Carried {
  data = new Map<string, string>();
  effectAllowed = "all";
  dropEffect = "none";
  files: File[] = [];
  get types() {
    return [...this.data.keys()];
  }
  setData(type: string, value: string) {
    this.data.set(type, value);
  }
  getData(type: string) {
    return this.data.get(type) ?? "";
  }
}

// jsdom has no DragEvent: what a handler reads is put on a plain one.
function send(
  to: Node,
  type: string,
  dataTransfer: Carried,
  over: Record<string, unknown> = {},
) {
  const event = new Event(type, { bubbles: true, cancelable: true });
  Object.assign(event, { dataTransfer, clientX: 0, clientY: 0, ...over });
  act(() => {
    to.dispatchEvent(event);
  });
  return event;
}

const row = (id: string) =>
  document.querySelector<HTMLElement>(`[data-block="${id}"]`)!;
const words = (id: string) =>
  row(id).querySelector<HTMLElement>('[role="textbox"]')!;
const titleEl = () => screen.getByRole("textbox", { name: "title" });
const text = (id: string) => now.blocks.find((b) => b.id === id)!.text;
const order = () => now.blocks.map((b) => b.id).join("");

// The text node and offset a number of characters into an element.
function pointIn(el: Element, at: number): [Node, number] {
  const walker = document.createTreeWalker(el, NodeFilter.SHOW_TEXT);
  let left = at;
  while (walker.nextNode()) {
    const node = walker.currentNode as Text;
    if (left <= node.length) return [node, left];
    left -= node.length;
  }
  return [el, el.childNodes.length];
}
function select(el: Element, start: number, end: number) {
  const range = document.createRange();
  range.setStart(...pointIn(el, start));
  range.setEnd(...pointIn(el, end));
  getSelection()!.removeAllRanges();
  getSelection()!.addRange(range);
}

// Takes up the selected words of a line, as a browser starts such a
// drag: with the words written as text before the page hears of it.
function take(el: Element, start: number, end: number) {
  select(el, start, end);
  const dt = new Carried();
  dt.setData("text/plain", el.textContent!.slice(start, end));
  send(pointIn(el, start + 1)[0], "dragstart", dt);
  return dt;
}

// Lets words go `at` characters into an element.
function letGo(
  el: Element,
  at: number,
  dt: Carried,
  over: Record<string, unknown> = {},
) {
  const [offsetNode, offset] = pointIn(el, at);
  document.caretPositionFromPoint = () =>
    ({ offsetNode, offset }) as CaretPosition;
  const overEvent = send(el, "dragover", dt, over);
  const drop = send(el, "drop", dt, over);
  send(el, "dragend", dt);
  return { over: overEvent, drop };
}

const ctrlZ = () =>
  fireEvent.keyDown(document.body, { code: "KeyZ", ctrlKey: true });

beforeEach(() => {
  writes = 0;
  mount(<Screen />);
});
afterEach(() => {
  Reflect.deleteProperty(document, "caretPositionFromPoint");
});

describe("a line dragged by its handle", () => {
  const handle = (id: string) =>
    row(id).querySelector<HTMLElement>("button[draggable]")!;
  const lift = (id: string) => {
    const dt = new Carried();
    send(handle(id), "dragstart", dt);
    return dt;
  };
  // A row's box is all zeroes in jsdom: above zero is its lower half.
  const dropOn = (id: string, dt: Carried, lower = false) => {
    const at = { clientY: lower ? 1 : -1 };
    const over = send(words(id), "dragover", dt, at);
    const drop = send(words(id), "drop", dt, at);
    send(handle("b"), "dragend", dt);
    return { over, drop };
  };

  it("carries no words for a browser to write anywhere", () => {
    expect(lift("b").types).toEqual([LINE_DRAG]);
  });

  it("moves the line and writes it nowhere else", () => {
    const { drop } = dropOn("a", lift("b"));
    expect(drop.defaultPrevented).toBe(true);
    expect(order()).toBe("baceh");
    expect(text("a")).toBe(DOC[0].text);
  });

  it("changes nothing let go on its own line", () => {
    const { over, drop } = dropOn("b", lift("b"), true);
    expect(over.defaultPrevented).toBe(true);
    expect(drop.defaultPrevented).toBe(true);
    expect(writes).toBe(0);
  });

  it("lands between two rows where the mark shows", () => {
    const dt = lift("b");
    send(words("c"), "dragover", dt, { clientY: 1 });
    const gap = row("c").parentElement!;
    expect(send(gap, "dragover", dt).defaultPrevented).toBe(true);
    send(gap, "drop", dt);
    expect(order()).toBe("acbeh");
  });

  // WebKitGTK says nothing of a drag that was given up.
  it("stays where it is when words are dragged after it was given up", () => {
    lift("h");
    letGo(words("a"), 3, take(words("b"), 6, 14));
    expect(order()).toBe("abceh");
    expect(text("b")).toBe("bravo delta");
  });

  it("is taken back by one Ctrl+Z", () => {
    dropOn("h", lift("b"), true);
    expect(order()).toBe("acehb");
    expect(ctrlZ()).toBe(false);
    expect(order()).toBe("abceh");
    expect(ctrlZ()).toBe(true);
  });
});

describe("words dragged to another place", () => {
  it("move to another line, once, and leave theirs", () => {
    const dt = take(words("b"), 6, 14);
    const { drop } = letGo(words("a"), 3, dt);
    expect(drop.defaultPrevented).toBe(true);
    // Said to be a copy, so that the browser deletes nothing itself.
    expect(dt.dropEffect).toBe("copy");
    expect(text("a")).toBe(`alpcharlie ha <b>bold</b> ${LINK} tail`);
    expect(text("b")).toBe("bravo delta");
    expect(writes).toBe(1);
  });

  it("move within their own line", () => {
    letGo(words("b"), 19, take(words("b"), 6, 14));
    expect(text("b")).toBe("bravo deltacharlie ");
  });

  it("stay where let go on themselves", () => {
    letGo(words("b"), 8, take(words("b"), 6, 14));
    expect(writes).toBe(0);
    letGo(words("b"), 0, take(words("b"), 6, 14));
    expect(writes).toBe(1);
  });

  it("keep their marks and links", () => {
    // "bold link"
    letGo(words("b"), 0, take(words("a"), 6, 15));
    expect(text("b")).toBe(`<b>bold</b> ${LINK}bravo charlie delta`);
    expect(text("a")).toBe("alpha  tail");
  });

  it("keep the mark they were taken out of", () => {
    letGo(words("b"), 0, take(words("a"), 7, 9));
    expect(text("b")).toBe("<b>ol</b>bravo charlie delta");
    expect(text("a")).toBe(`alpha <b>bd</b> ${LINK} tail`);
  });

  it("move a whole line's words to a to-do", () => {
    letGo(words("c"), 4, take(words("b"), 0, 19));
    expect(text("b")).toBe("");
    expect(text("c")).toBe("todobravo charlie delta words");
  });

  it("move into code without the styles a browser adds", () => {
    letGo(words("h"), 7, take(words("b"), 6, 14));
    expect(text("h")).toBe("use <code>runcharlie  code</code> here");
  });

  it("move to the title and leave their line", () => {
    letGo(titleEl(), 4, take(words("b"), 6, 14));
    expect(now.title).toBe("Titlcharlie e words");
    expect(text("b")).toBe("bravo delta");
    expect(writes).toBe(1);
  });

  it("move from the title to a line", () => {
    letGo(words("b"), 0, take(titleEl(), 0, 6));
    expect(now.title).toBe("words");
    expect(text("b")).toBe("Title bravo charlie delta");
  });

  it("are copied with Ctrl held", () => {
    const dt = take(words("b"), 6, 14);
    letGo(words("a"), 3, dt, { ctrlKey: true });
    expect(text("a")).toBe(`alpcharlie ha <b>bold</b> ${LINK} tail`);
    expect(text("b")).toBe(DOC[1].text);
  });

  // WebKit says a held Ctrl only so.
  it("are copied where the drag may but copy", () => {
    const dt = take(words("b"), 6, 14);
    dt.effectAllowed = "copy";
    letGo(words("a"), 3, dt);
    expect(text("a")).toBe(`alpcharlie ha <b>bold</b> ${LINK} tail`);
    expect(text("b")).toBe(DOC[1].text);
  });

  it("are not let go on a table", () => {
    const dt = take(words("b"), 6, 14);
    const cell = row("e").querySelector("td")!;
    expect(send(cell, "dragover", dt).defaultPrevented).toBe(true);
    expect(dt.dropEffect).toBe("none");
    expect(writes).toBe(0);
  });

  it("do nothing where their line was written meanwhile", () => {
    const dt = take(words("b"), 6, 14);
    act(() => another("b", "rewritten"));
    letGo(words("a"), 3, dt);
    expect(writes).toBe(0);
    letGo(words("a"), 3, take(words("b"), 0, 3));
    expect(writes).toBe(1);
  });

  it("are taken back by one Ctrl+Z", () => {
    letGo(words("a"), 3, take(words("b"), 6, 14));
    expect(ctrlZ()).toBe(false);
    expect(text("a")).toBe(DOC[0].text);
    expect(text("b")).toBe(DOC[1].text);
  });

  it("are taken back with their title", () => {
    letGo(titleEl(), 4, take(words("b"), 6, 14));
    ctrlZ();
    expect(now.title).toBe("Title words");
    expect(text("b")).toBe(DOC[1].text);
  });

  it("leave another person's line as they wrote it on Ctrl+Z", () => {
    letGo(words("a"), 3, take(words("b"), 6, 14));
    act(() => another("c", "theirs"));
    ctrlZ();
    expect(text("b")).toBe(DOC[1].text);
    expect(text("c")).toBe("theirs");
  });

  it("leave Ctrl+Z to the browser after writing on", () => {
    letGo(words("a"), 3, take(words("b"), 6, 14));
    words("c").innerHTML = "todo words more";
    fireEvent.input(words("c"));
    expect(ctrlZ()).toBe(true);
    // A drag after that writing is taken back.
    letGo(words("a"), 0, take(words("b"), 0, 3));
    expect(ctrlZ()).toBe(false);
  });
});

describe("text dragged from another window", () => {
  const outside = (value: string) => {
    const dt = new Carried();
    dt.setData("text/plain", value);
    return dt;
  };

  it("is written once where it is let go", () => {
    const { drop } = letGo(words("b"), 5, outside(" <new>"));
    expect(drop.defaultPrevented).toBe(true);
    expect(text("b")).toBe("bravo &lt;new&gt; charlie delta");
    expect(writes).toBe(1);
  });

  it("makes a line of each further line", () => {
    letGo(words("b"), 19, outside(" one\ntwo"));
    expect(text("b")).toBe("bravo charlie delta one");
    expect(now.blocks[2]).toMatchObject({ type: "p", text: "two" });
  });

  it("is written into the title once", () => {
    letGo(titleEl(), 0, outside("New "));
    expect(now.title).toBe("New Title words");
  });
});

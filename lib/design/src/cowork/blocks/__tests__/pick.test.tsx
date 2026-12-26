import { act, fireEvent, screen } from "@testing-library/react";
import { useLayoutEffect, useState } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { makePage, mount } from "../../../testing/cowork";
import { toMarkdown } from "../../editor/markdown";
import type { Block, Page } from "../../port/model";
import { Blocks } from "../blocks";

const line = (id: string, text: string, over: Partial<Block> = {}): Block => ({
  id,
  type: "p",
  text,
  by: "me",
  ...over,
});
const DOC: Block[] = [
  line("a", "alpha <b>bold</b> words"),
  line("b", "bravo", { type: "h1" }),
  line("c", "charlie", { type: "bullet" }),
  line("x", "", {
    type: "hidden",
    source: { markdown: "<!-- x -->", place: 0 },
  }),
  line("d", "delta", { type: "todo", checked: true }),
  line("t", "", { type: "table", rows: [["th"], ["td"]] }),
  line("e", "echo"),
];

let now: Block[];
let another: (blocks: (was: Block[]) => Block[]) => void;
let setReadOnly: (on: boolean) => void;
let writes: number;

function Screen({ doc, onlyRead }: { doc: Block[]; onlyRead: boolean }) {
  const [readOnly, setOnlyRead] = useState(onlyRead);
  const [page, setPage] = useState<Page>(() =>
    makePage("pg", { blocks: structuredClone(doc) }),
  );
  useLayoutEffect(() => {
    now = page.blocks;
    setReadOnly = setOnlyRead;
    another = (change) =>
      setPage((was) => ({ ...was, blocks: change(was.blocks) }));
  });
  const none = vi.fn();
  return (
    <Blocks
      page={page}
      readOnly={readOnly}
      titleOf={(id) => (id === "node" ? "A page" : undefined)}
      actions={{
        go: none,
        setBlocks: (blocks) => {
          writes++;
          setPage((was) => ({ ...was, blocks }));
        },
        setView: none,
        createPage: () => "made",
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
  );
}

class Clip {
  data = new Map<string, string>();
  files: File[] = [];
  get types() {
    return [...this.data.keys()];
  }
  setData = (type: string, value: string) => void this.data.set(type, value);
  getData = (type: string) => this.data.get(type) ?? "";
}

const row = (id: string) =>
  document.querySelector<HTMLElement>(`[data-block="${id}"]`)!;
const field = (id: string) =>
  row(id).querySelector<HTMLElement>('[role="textbox"]')!;
const order = () => now.map((b) => b.id).join("");
const picked = () =>
  [...document.querySelectorAll<HTMLElement>("[data-picked]")]
    .map((el) => el.dataset.block)
    .join("");
const said = () => toMarkdown(now, () => "A page");

const down = (el: Element) => fireEvent.mouseDown(el, { button: 0, detail: 1 });
const over = (el: Element) => fireEvent.mouseMove(el, { buttons: 1 });
// Drags the mouse from the words of one line to another's.
function pull(from: string, ...to: string[]) {
  down(field(from));
  for (const id of to) over(row(id));
  fireEvent.mouseUp(row(to.at(-1)!));
}
const key = (name: string, over: KeyboardEventInit = {}) =>
  fireEvent.keyDown(document.activeElement!, { key: name, ...over });
const ctrlZ = () =>
  fireEvent.keyDown(document.activeElement!, { code: "KeyZ", ctrlKey: true });

function clip(type: string, clipboardData = new Clip()) {
  const event = new Event(type, { bubbles: true, cancelable: true });
  Object.assign(event, { clipboardData });
  act(() => void document.activeElement!.dispatchEvent(event));
  return { clipboardData, taken: event.defaultPrevented };
}

function carry(from: string, to: string, lower: boolean) {
  const data = new Clip();
  const dataTransfer = Object.assign(data, {
    effectAllowed: "all",
    dropEffect: "none",
  });
  const send = (el: Element, type: string) => {
    const event = new Event(type, { bubbles: true, cancelable: true });
    // A row's box is all zeroes in jsdom: above zero is its lower half.
    const at = { clientX: 0, clientY: lower ? 1 : -1 };
    Object.assign(event, { dataTransfer, ...at });
    act(() => void el.dispatchEvent(event));
  };
  const handle = row(from).querySelector("button[draggable]")!;
  down(handle);
  send(handle, "dragstart");
  send(row(to), "dragover");
  send(row(to), "drop");
  send(handle, "dragend");
}

const start = (doc = DOC, onlyRead = false) =>
  mount(<Screen doc={doc} onlyRead={onlyRead} />);

beforeEach(() => {
  writes = 0;
  Range.prototype.getClientRects = () =>
    [] as unknown as ReturnType<Range["getClientRects"]>;
});
afterEach(() => {
  Reflect.deleteProperty(Range.prototype, "getClientRects");
  Reflect.deleteProperty(document, "caretPositionFromPoint");
});

describe("lines picked with the mouse", () => {
  beforeEach(() => void start());

  it("are the line it began in and every one up to the pointer", () => {
    pull("b", "c", "d");
    expect(picked()).toBe("bcd");
    expect(screen.getByText("linesPicked n=3")).toBeTruthy();
    pull("d", "a");
    expect(picked()).toBe("abcd");
  });

  it("follow the pointer back", () => {
    pull("b", "e", "c");
    expect(picked()).toBe("bc");
  });

  it("are none while the pointer stays in its line", () => {
    pull("b", "b");
    expect(picked()).toBe("");
  });

  it("have the keys, whatever took them while the button was held", () => {
    down(field("b"));
    // WebKit selects on, in the line under the pointer.
    expect(over(row("b"))).toBe(true);
    expect(over(row("c"))).toBe(false);
    field("c").focus();
    getSelection()!.setPosition(field("c"), 0);
    fireEvent.mouseUp(row("c"));
    expect(field("c").contains(getSelection()!.anchorNode)).toBe(false);
    key("Delete");
    expect(order()).toBe("axdte");
  });

  it("are words again once the pointer is back in its line", () => {
    const words = field("b").firstChild!;
    down(field("b"));
    getSelection()!.setBaseAndExtent(words, 1, words, 3);
    over(row("c"));
    expect(getSelection()!.isCollapsed).toBe(true);
    document.caretPositionFromPoint = () =>
      ({ offsetNode: words, offset: 4 }) as unknown as CaretPosition;
    over(row("b"));
    expect(picked()).toBe("");
    expect(getSelection()!.toString()).toBe("rav");
  });

  it("are let go by Escape and by a press elsewhere", () => {
    pull("b", "c");
    key("Escape");
    expect(picked()).toBe("");
    expect(document.activeElement).toBe(field("c"));
    pull("b", "c");
    down(document.body);
    expect(picked()).toBe("");
    expect(writes).toBe(0);
  });

  it("are not begun once the button was let go out of sight", () => {
    down(field("b"));
    fireEvent.mouseMove(row("c"), { buttons: 0 });
    over(row("c"));
    expect(picked()).toBe("");
  });

  it("are not begun by a drag of words", () => {
    down(field("b"));
    fireEvent.dragStart(field("b"));
    over(row("c"));
    expect(picked()).toBe("");
  });
});

describe("lines picked with Shift and an arrow", () => {
  beforeEach(() => void start());
  const caretIn = (id: string) => {
    field(id).focus();
    getSelection()!.collapse(field(id).firstChild!, 0);
  };

  it("grow and shrink a line at a time", () => {
    caretIn("b");
    key("ArrowDown", { shiftKey: true });
    expect(picked()).toBe("bc");
    key("ArrowDown", { shiftKey: true });
    expect(picked()).toBe("bcd");
    key("ArrowUp", { shiftKey: true });
    key("ArrowUp", { shiftKey: true });
    key("ArrowUp", { shiftKey: true });
    expect(picked()).toBe("ab");
  });

  it("begin only at the edge of a line's words", () => {
    Range.prototype.getClientRects = () =>
      [new DOMRect(0, 0, 0, 20)] as unknown as ReturnType<
        Range["getClientRects"]
      >;
    field("b").getBoundingClientRect = () => new DOMRect(0, 0, 100, 40);
    caretIn("b");
    key("ArrowDown", { shiftKey: true });
    expect(picked()).toBe("");
    key("ArrowUp", { shiftKey: true });
    expect(picked()).toBe("ab");
  });

  it("move together with Alt and an arrow", () => {
    caretIn("b");
    key("ArrowDown", { shiftKey: true });
    key("ArrowUp", { altKey: true });
    expect(order()).toBe("bcaxdte");
    expect(picked()).toBe("bc");
    ctrlZ();
    expect(now).toEqual(DOC);
  });
});

describe("picked lines", () => {
  beforeEach(() => void start());

  it.each(["Delete", "Backspace"])("go with %s, and no other does", (name) => {
    pull("b", "d");
    key(name);
    // A line the page draws nothing for was not picked.
    expect(now).toEqual(DOC.filter((b) => !"bcd".includes(b.id)));
    expect(writes).toBe(1);
    expect(document.activeElement).toBe(field("a"));
    ctrlZ();
    expect(now).toEqual(DOC);
    expect(picked()).toBe("");
  });

  it("leave a line to write in where all of them go", () => {
    pull("a", "e");
    key("Delete");
    expect(now.filter((b) => b.type !== "hidden")).toMatchObject([
      { type: "p", text: "" },
    ]);
    ctrlZ();
    expect(now).toEqual(DOC);
  });

  it("do not take a line another person put among them since", () => {
    pull("b", "d");
    act(() =>
      another((was) => was.toSpliced(2, 0, line("n", "new", { by: "minji" }))),
    );
    expect(picked()).toBe("bcd");
    key("Delete");
    expect(order()).toBe("anxte");
  });

  it("are not written over by a letter typed", () => {
    pull("b", "d");
    key("q");
    key("Enter");
    expect(now).toEqual(DOC);
  });

  it("are copied as text and come back as the lines they were", () => {
    pull("b", "t");
    const { clipboardData } = clip("copy");
    expect(clipboardData.getData("text/plain")).toBe(
      "bravo\n- charlie\n[x] delta\nth\ntd",
    );
    expect(writes).toBe(0);
    key("Escape");
    down(field("e"));
    field("e").focus();
    fireEvent.paste(field("e"), { clipboardData });
    expect(order().slice(0, 7)).toBe("abcxdte");
    expect(now.slice(7).map((b) => [b.type, b.text])).toEqual([
      ["h1", "bravo"],
      ["bullet", "charlie"],
      ["todo", "delta"],
      ["p", "| th |"],
      ["p", "| --- |"],
      ["p", "| td |"],
    ]);
    expect(new Set(now.map((b) => b.id)).size).toBe(now.length);
    ctrlZ();
    expect(now).toEqual(DOC);
  });

  it("are cut once, and stand once where they are pasted", () => {
    const before = said().split("\n").sort();
    pull("b", "d");
    const { clipboardData } = clip("cut");
    expect(order()).toBe("axte");
    fireEvent.paste(field("e"), { clipboardData });
    expect(said().split("\n").sort()).toEqual(before);
    ctrlZ();
    ctrlZ();
    expect(now).toEqual(DOC);
  });

  it("are told to WebKit as something to copy, and only then", () => {
    field("a").focus();
    expect(clip("beforecopy").taken).toBe(false);
    expect(clip("copy").taken).toBe(false);
    pull("b", "c");
    const { taken, clipboardData } = clip("beforecut");
    expect(taken).toBe(true);
    expect(clipboardData.types).toEqual([]);
    expect(writes).toBe(0);
  });

  it("leave the keys of another field to it", () => {
    pull("b", "c");
    act(() => field("e").focus());
    expect(clip("cut").taken).toBe(false);
    key("Delete");
    expect(now).toEqual(DOC);
  });

  it("are picked no more once the page is only read", () => {
    pull("b", "c");
    act(() => setReadOnly(true));
    expect(picked()).toBe("");
    key("Delete");
    expect(now).toEqual(DOC);
  });

  it("go together by the handle of any one of them", () => {
    pull("b", "d");
    carry("c", "e", true);
    expect(order()).toBe("axtebcd");
    expect(picked()).toBe("bcd");
    ctrlZ();
    expect(now).toEqual(DOC);
  });

  it("stay where they are let go on one of themselves", () => {
    pull("b", "d");
    carry("b", "c", true);
    expect(now).toEqual(DOC);
    expect(writes).toBe(0);
  });

  it("are let go by the handle of another line, which goes alone", () => {
    pull("b", "c");
    carry("e", "a", false);
    expect(order()).toBe("eabcxdt");
    expect(picked()).toBe("");
  });
});

// Whatever is picked and wherever it goes, every line is there once.
describe("a page with columns", () => {
  const COLUMNS: Block[] = [
    line("a", "a"),
    line("(", "", { type: "columns" }),
    line("b", "b"),
    line("c", "c"),
    line("|", "", { type: "column" }),
    line("d", "d"),
    line(")", "", { type: "columnsEnd" }),
    line("p", "", { type: "collection" }),
    line("e", "e"),
  ];
  const LINES = ["a", "b", "c", "d", "e"];
  const drawn = () => order().replace(/[(|)]/g, "");
  const pairs = LINES.flatMap((from, i) =>
    LINES.slice(i + 1).map((to) => [from, to] as const),
  );

  it.each(pairs)("keeps each line once as %s to %s go about", (from, to) => {
    const ids = "abcdpe".slice(
      "abcdpe".indexOf(from),
      "abcdpe".indexOf(to) + 1,
    );
    for (const near of LINES)
      for (const lower of [true, false]) {
        const { unmount } = start(COLUMNS);
        pull(from, to);
        expect(picked()).toBe(ids);
        carry(from, near, lower);
        expect([...drawn()].sort().join("")).toBe("abcdep");
        expect(drawn()).toContain(ids);
        if (order() !== COLUMNS.map((b) => b.id).join("")) ctrlZ();
        expect(now).toEqual(COLUMNS);
        unmount();
      }
    start(COLUMNS);
    pull(from, to);
    key("Delete");
    const rest = [..."abcdpe"].filter((id) => !ids.includes(id)).join("");
    if (rest) expect(drawn()).toBe(rest);
    ctrlZ();
    expect(now).toEqual(COLUMNS);
  });
});

describe("a page that is only read", () => {
  it("leaves lines to the browser's own selection, which changes none", () => {
    start(DOC, true);
    down(field("b"));
    getSelection()!.setBaseAndExtent(field("b"), 0, field("d"), 1);
    over(row("c"));
    over(row("d"));
    fireEvent.mouseUp(row("d"));
    expect(getSelection()!.toString()).toContain("charlie");
    expect(picked()).toBe("");
    expect(clip("cut").taken).toBe(false);
    key("Delete");
    expect(now).toEqual(DOC);
    expect(writes).toBe(0);
  });
});

import { fireEvent, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useLayoutEffect, useState } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { makePage, mount } from "../../../testing/cowork";
import { fromMarkdown, toMarkdown } from "../../editor/markdown";
import type { Block, Page } from "../../port/model";
import { Blocks, type BlocksActions } from "../blocks";

const OPEN = "<!-- columns -->";
const NEXT = "<!-- column -->";
const END = "<!-- /columns -->";
const lines = (...all: string[]) => all.join("\n");

let held: Block[];
const written = () => toMarkdown(held, () => "");

function Screen({ body }: { body: string }) {
  const [page, setPage] = useState<Page>(() =>
    makePage("pg", { blocks: fromMarkdown(body, "me") }),
  );
  useLayoutEffect(() => {
    held = page.blocks;
  });
  const none = vi.fn();
  return (
    <Blocks
      page={page}
      readOnly={false}
      titleOf={() => undefined}
      actions={
        {
          go: none,
          setBlocks: (blocks: Block[]) =>
            setPage((was) => ({ ...was, blocks })),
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
  );
}

const show = (body: string) => mount(<Screen body={body} />);
const field = (words: string) =>
  screen.getAllByRole("textbox").find((el) => el.textContent === words)!;
const rowOf = (words: string) =>
  field(words).closest<HTMLElement>("[data-block]")!;
const columnsShown = () =>
  [...document.querySelectorAll("[data-column]")].map((column) =>
    [...column.querySelectorAll('[role="textbox"]')].map((x) => x.textContent),
  );

const caretAt = (el: HTMLElement, offset: number) => {
  el.focus();
  const range = document.createRange();
  range.setStart(el.firstChild ?? el, offset);
  range.collapse(true);
  getSelection()!.removeAllRanges();
  getSelection()!.addRange(range);
};

const slash = async (words: string, option: string | RegExp) => {
  const el = field(words);
  el.textContent = "/";
  caretAt(el, 1);
  fireEvent.input(el);
  await userEvent.click(await screen.findByRole("option", { name: option }));
};

const menu = async (words: string, item: string) => {
  await userEvent.click(
    rowOf(words).querySelector<HTMLElement>('[aria-label="lineMenu"]')!,
  );
  await userEvent.click(screen.getByRole("menuitem", { name: item }));
};

const TWO = lines("top", OPEN, "a", "b", NEXT, "c", END, "end");

beforeEach(() => {
  Range.prototype.getClientRects = () =>
    [] as unknown as ReturnType<Range["getClientRects"]>;
  Range.prototype.getBoundingClientRect = () => new DOMRect(0, 0, 0, 0);
});

describe("a page's columns", () => {
  it("stand side by side, their marks drawn as no line", () => {
    show(TWO);
    expect(columnsShown()).toEqual([["a", "b"], ["c"]]);
    expect(screen.getAllByRole("textbox")).toHaveLength(5);
  });

  it("draw a mark that is part of none as a line of its own", () => {
    show(lines("a", END));
    expect(columnsShown()).toEqual([]);
    expect(field(END)).toBeDefined();
    const el = field("a");
    el.textContent = "a!";
    fireEvent.input(el);
    expect(written()).toBe("a!");
  });

  it("keep such a line that is written on", () => {
    show(lines("a", END));
    const el = field(END);
    el.textContent = `${END}?`;
    fireEvent.input(el);
    expect(written()).toBe(lines("a", `${END}?`));
  });

  it("are made from the / menu", async () => {
    show(lines("a", ""));
    await slash("", "slash.two");
    expect(written()).toBe(lines("a", OPEN, "", NEXT, "", END, ""));
    expect(columnsShown()).toHaveLength(2);
  });

  it("are not made inside a column", async () => {
    show(TWO);
    const el = field("c");
    el.textContent = "c /";
    caretAt(el, 3);
    fireEvent.input(el);
    await screen.findByRole("listbox");
    expect(screen.queryByRole("option", { name: "slash.two" })).toBeNull();
  });

  it("pass a line from one to the other by its handle's menu", async () => {
    show(TWO);
    await menu("a", "toRightColumn");
    expect(written()).toBe(lines("top", OPEN, "b", NEXT, "c", "a", END, "end"));
    await menu("a", "toLeftColumn");
    expect(written()).toBe(lines("top", OPEN, "b", "a", NEXT, "c", END, "end"));
  });

  it("take a line in and let it out by Alt and an arrow", () => {
    show(TWO);
    const press = (key: string) => {
      caretAt(field("top"), 0);
      fireEvent.keyDown(field("top"), { key, altKey: true });
    };
    press("ArrowDown");
    expect(written()).toBe(lines(OPEN, "top", "a", "b", NEXT, "c", END, "end"));
    press("ArrowUp");
    expect(written()).toBe(TWO);
  });

  it("keep their marks at Backspace at a column's edge", () => {
    show(TWO);
    caretAt(field("c"), 0);
    fireEvent.keyDown(field("c"), { key: "Backspace" });
    expect(written()).toBe(TWO);
    caretAt(field("end"), 0);
    fireEvent.keyDown(field("end"), { key: "Backspace" });
    expect(written()).toBe(TWO);
  });

  it("go with the empty line Backspace takes from a column", () => {
    show(lines(OPEN, "a", NEXT, "", END));
    const el = field("");
    caretAt(el, 0);
    fireEvent.keyDown(el, { key: "Backspace" });
    expect(written()).toBe("a");
  });
});

describe("a line dragged to the side of another", () => {
  const data = new Map<string, string>();
  const dataTransfer = {
    setData: (type: string, value: string) => data.set(type, value),
    getData: (type: string) => data.get(type) ?? "",
    get types() {
      return [...data.keys()];
    },
    files: [],
    effectAllowed: "all",
    dropEffect: "none",
  };
  const drag = (from: string, to: string, x: number) => {
    data.clear();
    fireEvent.dragStart(rowOf(from).querySelector('[aria-label="lineMenu"]')!, {
      dataTransfer,
    });
    const row = rowOf(to);
    row.getBoundingClientRect = () => new DOMRect(0, 0, 600, 30);
    const over = new MouseEvent("dragover", {
      bubbles: true,
      cancelable: true,
      clientX: x,
      clientY: 20,
    });
    Object.assign(over, { dataTransfer });
    fireEvent(row, over);
    const mark = row.className;
    const drop = new MouseEvent("drop", {
      bubbles: true,
      cancelable: true,
      clientX: x,
      clientY: 20,
    });
    Object.assign(drop, { dataTransfer });
    fireEvent(row, drop);
    return mark;
  };

  it("makes columns there, the mark showing which side", () => {
    show(lines("a", "b"));
    expect(drag("b", "a", 590)).toContain("shadow-[2px_0");
    expect(written()).toBe(lines(OPEN, "a", NEXT, "b", END));
  });

  it("goes above or below where it is let go in the middle", () => {
    show(lines("a", "b"));
    drag("a", "b", 300);
    expect(written()).toBe(lines("b", "a"));
  });
});

describe("the line that places the pages inside", () => {
  const HERE = "<!-- collection -->";
  const BODY = lines(HERE, OPEN, "a", NEXT, "b", END, "end");

  it("moves past a whole group of columns, both ways, from its menu", async () => {
    show(BODY);
    const row = () =>
      document.querySelector<HTMLElement>(
        '[data-block]:not(:has([role="textbox"]))',
      )!;
    const move = async (item: string) => {
      await userEvent.click(
        row().querySelector<HTMLElement>('[aria-label="lineMenu"]')!,
      );
      await userEvent.click(
        screen.getByRole("menuitem", { name: new RegExp(item) }),
      );
    };
    await move("moveDown");
    expect(written()).toBe(lines(OPEN, "a", NEXT, "b", END, HERE, "end"));
    await move("moveUp");
    expect(written()).toBe(BODY);
  });

  it("is put where a view is asked for, and moved there from before", async () => {
    show(lines("a", "b", "c"));
    await slash("a", /view\.board/);
    expect(written()).toBe(lines(HERE, "b", "c"));
    await slash("c", /view\.table/);
    expect(written()).toBe(lines("b", HERE, ""));
  });

  it("is left where it is when a view is asked for in a column", async () => {
    show(BODY);
    await slash("a", /view\.board/);
    expect(written()).toBe(lines(HERE, "b", "end"));
  });
});

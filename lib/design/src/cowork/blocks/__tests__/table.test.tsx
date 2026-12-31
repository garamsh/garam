import { act, fireEvent, screen } from "@testing-library/react";
import { useEffect, useState } from "react";
import { describe, expect, it, vi } from "vitest";

import { makePage, mount } from "../../../testing/cowork";
import { fromMarkdown, toMarkdown } from "../../editor/markdown";
import type { Block } from "../../port/model";
import { Blocks } from "../blocks";

let now: Block[] = [];
const said = () => toMarkdown(now, () => "");

function Held({ markdown }: { markdown: string }) {
  const [blocks, setBlocks] = useState(() => fromMarkdown(markdown, "me"));
  useEffect(() => {
    now = blocks;
  });
  return (
    <Blocks
      page={makePage("pg", { blocks })}
      readOnly={false}
      titleOf={() => undefined}
      bot="loa"
      actions={{
        go: vi.fn(),
        setBlocks,
        setView: vi.fn(),
        createPage: vi.fn(async () => "made"),
        pickPage: vi.fn(),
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

const TABLE = "| a | b |\n| --- | --: |\n| c | d |";

const cells = () => [
  ...document
    .querySelector("table")!
    .querySelectorAll<HTMLElement>("[role=textbox]"),
];
const focused = () => cells().indexOf(document.activeElement as HTMLElement);
const type = (at: number, words: string) => {
  cells()[at].innerHTML = words;
  fireEvent.input(cells()[at]);
};
const press = (at: number, key: string, more = {}) => {
  act(() => cells()[at].focus());
  return fireEvent.keyDown(cells()[at], { key, ...more });
};

describe("a table on a page", () => {
  it("is shown as one, aligned as its dashes say", () => {
    mount(<Held markdown={TABLE} />);

    expect(cells().map((c) => c.textContent)).toEqual(["a", "b", "c", "d"]);
    expect(cells()[1].closest("th")).toHaveClass("text-right");
    // Its cells are no lines: the tools for a line's words pass them by.
    expect(document.querySelector("table [data-marks]")).toBeNull();
  });

  it("writes what is typed in a cell into its row of the body", () => {
    mount(<Held markdown={TABLE} />);

    type(3, "<b>e</b>");

    expect(said()).toBe("| a | b |\n| --- | --: |\n| c | **e** |");
  });

  it("goes through the cells by Tab, and makes a row past the last", () => {
    mount(<Held markdown={TABLE} />);

    press(0, "Tab");
    expect(focused()).toBe(1);
    press(1, "Tab", { shiftKey: true });
    expect(focused()).toBe(0);
    press(3, "Tab");
    expect(focused()).toBe(4);
    expect(said()).toBe(`${TABLE}\n|  |  |`);
  });

  it("goes down a column by Enter, putting no break in a cell", () => {
    mount(<Held markdown={TABLE} />);

    expect(press(1, "Enter")).toBe(false);
    expect(focused()).toBe(3);
    press(3, "Enter");
    expect(focused()).toBe(5);
    expect(press(0, "Enter", { shiftKey: true })).toBe(false);
  });

  it("is not deleted by Backspace on the line under it", () => {
    mount(<Held markdown={`${TABLE}\n`} />);
    const under = screen.getAllByRole("textbox").at(-1)!;
    act(() => under.focus());

    fireEvent.keyDown(under, { key: "Backspace" });

    expect(said()).toBe(TABLE);
    expect(focused()).toBe(3);
  });

  it("comes in whole where it is pasted on an empty line", () => {
    mount(<Held markdown="" />);

    fireEvent.paste(screen.getByRole("textbox"), {
      clipboardData: {
        files: [],
        types: ["text/plain"],
        getData: (kind: string) => (kind === "text/plain" ? TABLE : ""),
      },
    });

    expect(now.map((b) => b.type)).toEqual(["table"]);
    expect(said()).toBe(TABLE);
  });
});

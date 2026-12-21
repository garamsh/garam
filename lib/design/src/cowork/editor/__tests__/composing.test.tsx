import { act, fireEvent, render, screen } from "@testing-library/react";
import { useState } from "react";
import { describe, expect, it, vi } from "vitest";

import { composing } from "../composing";
import { Editable } from "../editable";
import { typing, useTyping } from "../typing";

const compose = (el: Element, type: string) =>
  act(() => {
    el.dispatchEvent(new CompositionEvent(type, { bubbles: true }));
  });

// What a browser does to a line while a Hangul syllable is built: the
// text under the caret changes before the character is final.
const browserWrites = (el: HTMLElement, text: string) => {
  el.textContent = text;
  fireEvent.input(el);
};

const WATCH = {
  childList: true,
  characterData: true,
  subtree: true,
  attributes: true,
};

function Line({ onChange }: { onChange: (html: string) => void }) {
  const [html, set] = useState("");
  return (
    <Editable
      label="line"
      html={html}
      onChange={(next) => {
        onChange(next);
        set(next);
      }}
    />
  );
}

describe("a character being composed", () => {
  it("reports nothing and changes no DOM until it is finished", () => {
    const onChange = vi.fn();
    render(<Line onChange={onChange} />);
    const line = screen.getByRole("textbox", { name: "line" });
    line.focus();

    compose(line, "compositionstart");
    expect(composing.on).toBe(true);

    const seen: MutationRecord[] = [];
    const watch = new MutationObserver((list) => seen.push(...list));
    browserWrites(line, "ㅎ");
    watch.observe(line, WATCH);
    // The editor's part of one more stroke: it hears the input event
    // and must neither report it nor touch the line.
    fireEvent.input(line);
    expect(watch.takeRecords()).toHaveLength(0);
    expect(onChange).not.toHaveBeenCalled();

    watch.disconnect();
    browserWrites(line, "한");
    compose(line, "compositionend");
    expect(composing.on).toBe(false);
    expect(onChange).toHaveBeenCalledTimes(1);
    expect(onChange).toHaveBeenCalledWith("한");
  });

  it("does not write a changed value into the line being composed", () => {
    const { rerender } = render(
      <Editable label="line" html="x" onChange={() => {}} />,
    );
    const line = screen.getByRole("textbox", { name: "line" });
    line.focus();
    compose(line, "compositionstart");
    line.textContent = "한";

    const watch = new MutationObserver(() => {});
    watch.observe(line, WATCH);
    rerender(<Editable label="line" html="a bot wrote" onChange={() => {}} />);
    expect(watch.takeRecords()).toHaveLength(0);
    expect(line.textContent).toBe("한");
    watch.disconnect();
    compose(line, "compositionend");
  });

  it("keeps a line being composed in as writable when it turns read-only, until the character ends", () => {
    const line = () => screen.getByRole("textbox", { name: "line" });
    const { rerender } = render(
      <Editable label="line" html="x" onChange={() => {}} />,
    );
    line().focus();
    compose(line(), "compositionstart");
    rerender(<Editable label="line" html="x" readOnly onChange={() => {}} />);
    expect(line()).toHaveAttribute("contenteditable", "true");
    compose(line(), "compositionend");
    expect(line()).toHaveAttribute("contenteditable", "false");
    expect(line()).toHaveAttribute("aria-readonly", "true");
  });

  it("turns a line nobody is composing in read-only at once", () => {
    const { rerender } = render(
      <Editable label="line" html="x" onChange={() => {}} />,
    );
    rerender(<Editable label="line" html="x" readOnly onChange={() => {}} />);
    expect(screen.getByRole("textbox", { name: "line" })).toHaveAttribute(
      "contenteditable",
      "false",
    );
  });

  it("writes a changed value into a line nobody is composing in", () => {
    const { rerender } = render(
      <Editable label="line" html="" onChange={() => {}} />,
    );
    rerender(<Editable label="line" html="<b>bot</b>" onChange={() => {}} />);
    expect(screen.getByRole("textbox", { name: "line" }).innerHTML).toBe(
      "<b>bot</b>",
    );
  });

  it("holds a bot's typing back from the screen until the character ends", () => {
    let draws = 0;
    function Screen() {
      const state = useTyping();
      draws++;
      return <p data-testid="shown">{state.shown["b-1"] ?? "-"}</p>;
    }
    render(<Screen />);
    const line = document.body;
    const before = draws;

    compose(line, "compositionstart");
    act(() => typing.show("b-1", 3));
    act(() => typing.moveCursor("b-1"));
    expect(draws).toBe(before);
    expect(screen.getByTestId("shown")).toHaveTextContent("-");

    compose(line, "compositionend");
    expect(screen.getByTestId("shown")).toHaveTextContent("3");
    // Both changes reach the screen in one redraw.
    expect(draws).toBe(before + 1);
    act(() => typing.show("b-1", null));
    act(() => typing.leave());
  });

  it("reports an input once when a browser ends composing early", () => {
    const onChange = vi.fn();
    render(<Line onChange={onChange} />);
    const line = screen.getByRole("textbox", { name: "line" });
    browserWrites(line, "가");
    fireEvent.input(line);
    expect(onChange).toHaveBeenCalledTimes(1);
  });

  it("runs the last of each key once, when composing ends", () => {
    const first = vi.fn();
    const second = vi.fn();
    const key = {};
    compose(document.body, "compositionstart");
    composing.after(key, first);
    composing.after(key, second);
    expect(second).not.toHaveBeenCalled();
    compose(document.body, "compositionend");
    expect(first).not.toHaveBeenCalled();
    expect(second).toHaveBeenCalledTimes(1);
  });

  it("ends a composition the window dropped without its end", () => {
    const run = vi.fn();
    compose(document.body, "compositionstart");
    composing.after({}, run);
    act(() => {
      window.dispatchEvent(new Event("blur"));
    });
    expect(composing.on).toBe(false);
    expect(run).toHaveBeenCalledTimes(1);
  });

  it("runs at once when nothing is being composed", () => {
    const run = vi.fn();
    composing.after({}, run);
    expect(run).toHaveBeenCalledTimes(1);
  });
});

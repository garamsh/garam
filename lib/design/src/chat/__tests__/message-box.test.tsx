// @vitest-environment jsdom
import {
  cleanup,
  createEvent as events,
  fireEvent,
  render,
  screen,
} from "@testing-library/react";
import { afterEach, describe, expect, test, vi } from "vitest";

import { MessageBox } from "../message-box";

afterEach(cleanup);

function show(disabled: boolean) {
  const sent = vi.fn();
  render(
    <form
      onSubmit={(event) => {
        event.preventDefault();
        sent();
      }}
    >
      <MessageBox
        aria-label="Message"
        defaultValue="hi"
        send={{ label: "Send", title: "Send", disabled }}
      />
    </form>,
  );
  return { sent, box: screen.getByRole("textbox", { name: "Message" }) };
}

describe("the message box", () => {
  test("sends on Enter", () => {
    const { sent, box } = show(false);
    fireEvent.keyDown(box, { key: "Enter" });
    expect(sent).toHaveBeenCalledTimes(1);
  });

  // The control for each is the plain Enter above, which does send.
  test.each([
    ["with Shift", { shiftKey: true }],
    ["while composing", { isComposing: true }],
    ["that ended a composition in Safari", { keyCode: 229 }],
  ])("does not send on an Enter %s", (_, held) => {
    const { sent, box } = show(false);
    fireEvent.keyDown(box, { key: "Enter", ...held });
    expect(sent).not.toHaveBeenCalled();
  });

  test("does not send while there is nothing to send", () => {
    const { sent, box } = show(true);
    fireEvent.keyDown(box, { key: "Enter" });
    expect(sent).not.toHaveBeenCalled();
  });
});

function offer(value: string) {
  const take = vi.fn();
  const box = (now: string, of = "m1") => (
    <MessageBox
      aria-label="Message"
      placeholder="Message Scout"
      value={now}
      onChange={() => {}}
      send={{ label: "Send", title: "Send", disabled: true }}
      suggestion={{ of, text: "run the tests", hint: "Press Tab to put it in" }}
      take={take}
    />
  );
  const { rerender } = render(box(value));
  return {
    take,
    box: screen.getByRole<HTMLTextAreaElement>("textbox", { name: "Message" }),
    write: (now: string, of?: string) => rerender(box(now, of)),
  };
}

describe("a suggestion in the message box", () => {
  test("stands faintly in the empty box and Tab takes it", () => {
    const { take, box } = offer("");
    expect(box.placeholder).toBe("run the tests");
    // False where the box kept the key for itself.
    expect(fireEvent.keyDown(box, { key: "Tab" })).toBe(false);
    expect(take).toHaveBeenCalledWith("run the tests");
  });

  test.each([
    ["with Shift", { shiftKey: true }],
    ["while composing", { isComposing: true }],
  ])("leaves a Tab %s to the page", (_, held) => {
    const { take, box } = offer("");
    expect(fireEvent.keyDown(box, { key: "Tab", ...held })).toBe(true);
    expect(take).not.toHaveBeenCalled();
  });

  test("is gone once anything is written, and stays gone", () => {
    const { take, box, write } = offer("");
    write("a");
    write("");
    expect(box.placeholder).toBe("Message Scout");
    expect(fireEvent.keyDown(box, { key: "Tab" })).toBe(true);
    expect(take).not.toHaveBeenCalled();
  });

  test("comes back after another message with the same words", () => {
    const { box, write } = offer("");
    write("a");
    write("", "m2");
    expect(box.placeholder).toBe("run the tests");
  });

  test("tells a screen reader the words and how to take them", () => {
    const { box, write } = offer("");
    const told = () =>
      document.getElementById(box.getAttribute("aria-describedby") ?? "");
    expect(told()?.textContent).toBe("run the tests. Press Tab to put it in");
    write("a");
    expect(box.hasAttribute("aria-describedby")).toBe(false);
  });

  // A tap: down and up with the pointer, after held milliseconds.
  function tap(box: HTMLElement, pointerType = "touch", held = 0) {
    const at = (ms: number, type: "pointerDown" | "pointerUp") => {
      const event = events[type](box, { pointerType });
      Object.defineProperty(event, "timeStamp", { value: ms });
      fireEvent(box, event);
    };
    at(1000, "pointerDown");
    box.focus();
    at(1000 + held, "pointerUp");
  }

  test("is taken by a touch of a box touched open, and not the first", () => {
    const { take, box } = offer("");
    // As a page does that focuses the box by itself.
    box.focus();
    tap(box);
    expect(take).not.toHaveBeenCalled();
    tap(box);
    expect(take).toHaveBeenCalledWith("run the tests");
  });

  test("is left by a long press, a click and a box since left", () => {
    const { take, box } = offer("");
    tap(box);
    tap(box, "touch", 800);
    tap(box, "mouse");
    box.blur();
    tap(box);
    expect(take).not.toHaveBeenCalled();
  });
});

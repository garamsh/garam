// @vitest-environment jsdom
import {
  act,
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
  test("opens with the caret behind what was written before", () => {
    const { box } = show(false);
    expect((box as HTMLTextAreaElement).selectionStart).toBe(2);
    expect((box as HTMLTextAreaElement).selectionEnd).toBe(2);
  });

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

describe("the button as it changes between send and stop", () => {
  const element = (value: string, run: () => unknown, sent: () => void) => (
    <form
      onSubmit={(event) => {
        event.preventDefault();
        sent();
      }}
    >
      <MessageBox
        aria-label="Message"
        value={value}
        onChange={() => {}}
        send={{ label: "Send", title: "Send", disabled: value === "" }}
        stop={{ label: "Stop", run }}
      />
    </form>
  );
  const button = (name: string) =>
    screen.getByRole("button", { name }) as HTMLButtonElement;

  test("keeps the focus", () => {
    const view = render(element("", vi.fn(), vi.fn()));
    button("Stop").focus();
    view.rerender(element("hi", vi.fn(), vi.fn()));
    expect(document.activeElement).toBe(button("Send"));
  });

  test("does not send on a press that began on stop", () => {
    const sent = vi.fn();
    const view = render(element("", vi.fn(), sent));
    fireEvent.pointerDown(button("Stop"));
    view.rerender(element("hi", vi.fn(), sent));
    fireEvent.click(button("Send"), { detail: 1 });
    expect(sent).not.toHaveBeenCalled();
    // The next press is one aimed at send.
    fireEvent.pointerDown(button("Send"));
    fireEvent.click(button("Send"), { detail: 1 });
    expect(sent).toHaveBeenCalledTimes(1);
  });

  test("takes no second press of a double one", () => {
    const run = vi.fn();
    render(element("", run, vi.fn()));
    fireEvent.click(button("Stop"), { detail: 2 });
    expect(run).not.toHaveBeenCalled();
  });

  test("sends on a key on the button after a press let go off it", () => {
    const sent = vi.fn();
    const view = render(element("", vi.fn(), sent));
    fireEvent.pointerDown(button("Stop"));
    view.rerender(element("hi", vi.fn(), sent));
    // A key on a button makes a click no pointer counted.
    fireEvent.click(button("Send"), { detail: 0 });
    expect(sent).toHaveBeenCalledTimes(1);
  });

  test("sends what is written while a stop waits for its answer", () => {
    const sent = vi.fn();
    const run = vi.fn(() => new Promise<void>(() => {}));
    const view = render(element("", run, sent));
    fireEvent.click(button("Stop"));
    view.rerender(element("hi", run, sent));
    expect(button("Send").getAttribute("aria-disabled")).toBeNull();
    fireEvent.click(button("Send"));
    expect(sent).toHaveBeenCalledTimes(1);
  });

  test("takes a press again where a stop is never answered", () => {
    vi.useFakeTimers();
    const run = vi.fn(() => new Promise<void>(() => {}));
    render(element("", run, vi.fn()));
    fireEvent.click(button("Stop"));
    act(() => vi.advanceTimersByTime(10_000));
    fireEvent.click(button("Stop"));
    expect(run).toHaveBeenCalledTimes(2);
    vi.useRealTimers();
  });

  test("takes no press until the stop is answered", async () => {
    let answer = () => {};
    const run = vi.fn(() => new Promise<void>((resolve) => (answer = resolve)));
    render(element("", run, vi.fn()));
    fireEvent.click(button("Stop"));
    fireEvent.click(button("Stop"));
    expect(run).toHaveBeenCalledTimes(1);
    expect(button("Stop").getAttribute("aria-disabled")).toBe("true");
    await act(async () => answer());
    fireEvent.click(button("Stop"));
    expect(run).toHaveBeenCalledTimes(2);
  });
});

describe("the message box while the bot works", () => {
  const box = (value: string, disabled: boolean) => {
    const sent = vi.fn();
    const stopped = vi.fn();
    render(
      <form
        onSubmit={(event) => {
          event.preventDefault();
          sent();
        }}
      >
        <MessageBox
          aria-label="Message"
          value={value}
          onChange={() => {}}
          send={{ label: "Send", title: "Send", disabled }}
          stop={{ label: "Stop", run: stopped }}
        />
      </form>,
    );
    return { sent, stopped };
  };

  test("stops the work where nothing is written or to be sent", () => {
    const { sent, stopped } = box("  ", true);
    fireEvent.click(screen.getByRole("button", { name: "Stop" }));
    expect(stopped).toHaveBeenCalledTimes(1);
    expect(sent).not.toHaveBeenCalled();
  });

  test.each([
    ["words are written", "hi", false],
    ["written words cannot go yet", "hi", true],
    ["files alone are to be sent", "", false],
  ])("offers no stop where %s", (_, value, disabled) => {
    box(value, disabled);
    expect(screen.queryByRole("button", { name: "Stop" })).toBeNull();
    expect(screen.getByRole("button", { name: "Send" })).toBeTruthy();
  });
});

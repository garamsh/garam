// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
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
  const box = (now: string) => (
    <MessageBox
      aria-label="Message"
      placeholder="Message Scout"
      value={now}
      onChange={() => {}}
      send={{ label: "Send", title: "Send", disabled: true }}
      suggestion="run the tests"
      take={take}
    />
  );
  const { rerender } = render(box(value));
  return {
    take,
    box: screen.getByRole<HTMLTextAreaElement>("textbox", { name: "Message" }),
    write: (now: string) => rerender(box(now)),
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

  test("is taken by a touch and not by a click of the mouse", () => {
    const { take, box } = offer("");
    fireEvent.pointerUp(box, { pointerType: "mouse" });
    expect(take).not.toHaveBeenCalled();
    fireEvent.pointerUp(box, { pointerType: "touch" });
    expect(take).toHaveBeenCalledWith("run the tests");
  });
});

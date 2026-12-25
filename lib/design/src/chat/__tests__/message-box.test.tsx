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

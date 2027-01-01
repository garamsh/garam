import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
} from "@testing-library/react";
import { LinkScreen } from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/app";
import { afterEach, beforeEach, expect, test, vi } from "vitest";

import { useLinkOpening } from "./useLinkOpening";

beforeEach(() => vi.useFakeTimers());
afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

const link = {
  screen: LinkScreen.LinkSeat,
  organization: "acme",
  request: "r1",
};
const pass = () => act(() => vi.advanceTimersByTimeAsync(1000));

function Screen(props: {
  core: Parameters<typeof useLinkOpening>[0];
  open: () => void;
  busy?: boolean;
  dialog?: boolean;
  field?: boolean;
}) {
  useLinkOpening(props.core, !!props.busy, props.open);
  return (
    <>
      {props.field !== false && <input aria-label="name" defaultValue="kept" />}
      {props.dialog && <div role="dialog" />}
    </>
  );
}

// A screen with nothing held, and a way to open an address on it.
async function screenOf(props: { busy?: boolean; dialog?: boolean } = {}) {
  let opened = () => {};
  let pending: typeof link | null = null;
  const core = {
    onLinkOpened: (on: () => void) => {
      opened = on;
      return () => {};
    },
    takeLink: async () => {
      const taken = pending;
      pending = null;
      return taken;
    },
  };
  const open = vi.fn();
  const view = render(<Screen core={core} open={open} {...props} />);
  await pass();
  return {
    open,
    set: (next: { busy?: boolean; dialog?: boolean; field?: boolean }) =>
      view.rerender(<Screen core={core} open={open} {...next} />),
    send: async () => {
      pending = link;
      act(() => opened());
      await pass();
    },
  };
}

test("an address opens at once on a screen that holds nothing", async () => {
  const { open, send } = await screenOf();
  await send();
  expect(open).toHaveBeenCalledOnce();
});

test.each([{ busy: true }, { dialog: true }])(
  "an address waits out %o, and opens once after it",
  async (held) => {
    const { open, send, set } = await screenOf(held);
    await send();
    expect(open).not.toHaveBeenCalled();

    set({});
    await pass();
    await pass();

    expect(open).toHaveBeenCalledOnce();
  },
);

test.each([5 * 60_000 - 5000, 5 * 60_000])(
  "an address held for %i ms opens only under five minutes",
  async (held) => {
    const { open, send, set } = await screenOf({ busy: true });
    await send();
    await act(() => vi.advanceTimersByTimeAsync(held));

    set({});
    await pass();

    expect(open).toHaveBeenCalledTimes(held < 5 * 60_000 ? 1 : 0);
  },
);

test.each(["checkbox", "radio"])(
  "a %s ticked holds no address",
  async (type) => {
    const { open, send } = await screenOf();
    const box = document.body.appendChild(document.createElement("input"));
    box.type = type;
    fireEvent.click(box);
    fireEvent.input(box);

    await send();

    expect(open).toHaveBeenCalledOnce();
    box.remove();
  },
);

test("an address waits while the caret is in an editor", async () => {
  const { open, send } = await screenOf();
  const editor = document.body.appendChild(document.createElement("div"));
  editor.setAttribute("contenteditable", "true");
  editor.tabIndex = 0;
  editor.focus();

  await send();
  expect(open).not.toHaveBeenCalled();

  editor.blur();
  await pass();
  expect(open).toHaveBeenCalledOnce();
  editor.remove();
});

test("an editor that cannot be written in holds no address", async () => {
  const { open, send } = await screenOf();
  const editor = document.body.appendChild(document.createElement("div"));
  editor.setAttribute("contenteditable", "false");
  editor.tabIndex = 0;
  editor.focus();

  await send();

  expect(open).toHaveBeenCalledOnce();
  editor.remove();
});

test.each(["emptied", "gone"])(
  "an address waits while a typed field holds its text, until it is %s",
  async (end) => {
    const { open, send, set } = await screenOf();
    const field = screen.getByRole("textbox");
    fireEvent.input(field, { target: { value: "half a sentence" } });
    await send();
    expect(open).not.toHaveBeenCalled();

    if (end === "gone") set({ field: false });
    else fireEvent.input(field, { target: { value: "" } });
    await pass();

    expect(open).toHaveBeenCalledOnce();
  },
);

import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
} from "@testing-library/react";
import { useState } from "react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";

import { Dialog, DialogContent, DialogTitle } from "../dialog";
import { Toast, Toaster } from "../toast";

beforeEach(() => {
  vi.useFakeTimers();
});

afterEach(() => {
  vi.useRealTimers();
  vi.restoreAllMocks();
  cleanup();
});

function stack(...titles: string[]) {
  return (
    <Toaster label="Notices" closeLabel="Close">
      {titles.map((title) => (
        <Toast key={title} title={title} close={() => {}} />
      ))}
    </Toaster>
  );
}

it("stands three at once and brings an older one up as a newer goes", () => {
  const { rerender } = render(stack("one", "two", "three", "four"));
  expect(screen.queryByText("one")).toBeNull();
  expect(screen.getByText("four")).toBeDefined();

  rerender(stack("one", "two", "three"));

  expect(screen.getByText("one")).toBeDefined();
});

it("leaves after its time, which stops while the pointer is on it", () => {
  const close = vi.fn();
  render(
    <Toaster label="Notices" closeLabel="Close">
      <Toast title="done" duration={1000} close={close} />
    </Toaster>,
  );
  act(() => vi.advanceTimersByTime(600));
  fireEvent.pointerEnter(screen.getByRole("status"));
  act(() => vi.advanceTimersByTime(5000));
  expect(close).not.toHaveBeenCalled();

  fireEvent.pointerLeave(screen.getByRole("status"));
  act(() => vi.advanceTimersByTime(400));

  expect(close).toHaveBeenCalledOnce();
});

it("stays without a time until it is closed", () => {
  const close = vi.fn();
  render(
    <Toaster label="Notices" closeLabel="Close">
      <Toast title="cut off" alert close={close} />
    </Toaster>,
  );
  act(() => vi.advanceTimersByTime(3_600_000));
  expect(close).not.toHaveBeenCalled();

  fireEvent.click(screen.getByRole("button", { name: "Close" }));

  expect(close).toHaveBeenCalledOnce();
});

it("is put away by a finger that takes it far enough", () => {
  const close = vi.fn();
  render(
    <Toaster label="Notices" closeLabel="Close">
      <Toast title="swiped" close={close} />
    </Toaster>,
  );
  const toast = screen.getByRole("status");
  const touch = (type: string, clientX: number) =>
    fireEvent(
      toast,
      Object.assign(new MouseEvent(type, { bubbles: true, clientX }), {
        pointerType: "touch",
      }),
    );

  touch("pointerdown", 200);
  touch("pointerup", 180);
  expect(close).not.toHaveBeenCalled();
  touch("pointerdown", 200);
  touch("pointerup", 80);

  expect(close).toHaveBeenCalledOnce();
});

it("stays where a swipe is cancelled or a finger scrolls instead", () => {
  const close = vi.fn();
  render(
    <Toaster label="Notices" closeLabel="Close">
      <Toast title="held" close={close} />
    </Toaster>,
  );
  const toast = screen.getByRole("status");
  const touch = (type: string, clientX: number, clientY = 0) =>
    fireEvent(
      toast,
      Object.assign(
        new MouseEvent(type, { bubbles: true, clientX, clientY }),
        { pointerType: "touch" },
      ),
    );

  touch("pointerdown", 200);
  touch("pointermove", 80);
  touch("pointercancel", 80);
  expect(toast.style.translate).toBe("");
  touch("pointerdown", 200);
  touch("pointermove", 190, 90);
  touch("pointerup", 80, 90);

  expect(close).not.toHaveBeenCalled();
});

function timed(close: () => void, titles: string[]) {
  return (
    <Toaster label="Notices" closeLabel="Close">
      {titles.map((title) => (
        <Toast
          key={title}
          title={title}
          duration={1000}
          close={title === "one" ? close : () => {}}
        />
      ))}
    </Toaster>
  );
}

it("keeps the time left of one that waits behind newer ones", () => {
  const close = vi.fn();
  const { rerender } = render(timed(close, ["one"]));
  act(() => vi.advanceTimersByTime(600));
  rerender(timed(close, ["one", "two", "three", "four"]));
  act(() => vi.advanceTimersByTime(5000));
  expect(close).not.toHaveBeenCalled();

  rerender(timed(close, ["one"]));
  act(() => vi.advanceTimersByTime(400));

  expect(close).toHaveBeenCalledOnce();
});

it("does not read again one that comes back", () => {
  const { rerender } = render(stack("one"));
  rerender(stack("one", "two", "three", "four"));
  rerender(stack("one"));

  const back = screen.getByText("one").closest("[data-slot=toast]")!;
  expect(back.getAttribute("aria-live")).toBe("off");
  expect(screen.queryByRole("status")).toBeNull();
});

it.each([
  ["the window has no focus", "focus"],
  ["the window is hidden", "visibility"],
])("stops its time while %s", (_name, what) => {
  const close = vi.fn();
  const away =
    what === "focus"
      ? vi.spyOn(document, "hasFocus").mockReturnValue(false)
      : vi.spyOn(document, "visibilityState", "get").mockReturnValue("hidden");
  render(timed(close, ["one"]));
  act(() => vi.advanceTimersByTime(5000));
  expect(close).not.toHaveBeenCalled();

  away.mockRestore();
  act(() => {
    window.dispatchEvent(new Event("focus"));
  });
  act(() => vi.advanceTimersByTime(1000));

  expect(close).toHaveBeenCalledOnce();
});

function withUndo(phone: boolean) {
  vi.spyOn(window, "innerWidth", "get").mockReturnValue(phone ? 390 : 1440);
  vi.spyOn(window, "matchMedia").mockImplementation(
    (query) =>
      ({
        matches: phone,
        media: query,
        addEventListener: () => {},
        removeEventListener: () => {},
      }) as unknown as MediaQueryList,
  );
  return render(
    <Toaster label="Notices" closeLabel="Close">
      <Toast
        title="removed"
        first
        action={{ label: "Undo", run: () => {} }}
        close={() => {}}
      />
      <Toast title="two" close={() => {}} />
      <Toast title="three" close={() => {}} />
      <Toast title="four" close={() => {}} />
    </Toaster>,
  );
}

it("does not let newer ones push an undo out", () => {
  withUndo(false);
  expect(screen.getByText("removed")).toBeDefined();
  expect(screen.queryByText("two")).toBeNull();
});

it("stands one alone on a phone, the undo before the newer", () => {
  withUndo(true);
  expect(screen.getByText("removed")).toBeDefined();
  expect(screen.queryByText("four")).toBeNull();
});

it("closes on Escape and passes the focus to the next", () => {
  function Two() {
    const [left, setLeft] = useState(["one", "two"]);
    return (
      <Toaster label="Notices" closeLabel="Close">
        <button type="button">before</button>
        {left.map((title) => (
          <Toast
            key={title}
            title={title}
            close={() => setLeft((all) => all.filter((t) => t !== title))}
          />
        ))}
      </Toaster>
    );
  }
  render(<Two />);
  const before = screen.getByRole("button", { name: "before" });
  const [first] = screen.getAllByRole("button", { name: "Close" });
  act(() => before.focus());
  act(() => first.focus());

  fireEvent.keyDown(first, { key: "Escape" });
  const next = screen.getByRole("button", { name: "Close" });
  expect(document.activeElement).toBe(next);

  fireEvent.keyDown(next, { key: "Escape" });
  expect(document.activeElement).toBe(before);
});

it("is pressed without closing the dialog it stands over", () => {
  const change = vi.fn();
  const run = vi.fn();
  render(
    <Toaster label="Notices" closeLabel="Close">
      <Dialog open onOpenChange={change}>
        <DialogContent aria-describedby={undefined}>
          <DialogTitle>Asked</DialogTitle>
        </DialogContent>
      </Dialog>
      <Toast title="cut off" action={{ label: "Again", run }} close={() => {}} />
    </Toaster>,
  );
  act(() => vi.advanceTimersByTime(10));
  const again = screen.getByText("Again");

  fireEvent.pointerDown(again);
  fireEvent.click(again);

  expect(run).toHaveBeenCalledOnce();
  expect(change).not.toHaveBeenCalled();
});

it("gives a new mark the whole time and has it read again", () => {
  const close = vi.fn();
  const view = (mark: string, newer: string[]) => (
    <Toaster label="Notices" closeLabel="Close">
      <Toast title={mark} mark={mark} duration={1000} close={close} />
      {newer.map((title) => (
        <Toast key={title} title={title} close={() => {}} />
      ))}
    </Toaster>
  );
  const { rerender } = render(view("first", []));
  act(() => vi.advanceTimersByTime(900));
  rerender(view("first", ["a", "b", "c"]));
  rerender(view("first", []));
  expect(screen.getByText("first").closest('[aria-live="off"]')).not.toBeNull();

  rerender(view("second", []));
  expect(screen.getByRole("status").textContent).toContain("second");
  act(() => vi.advanceTimersByTime(900));
  expect(close).not.toHaveBeenCalled();
  act(() => vi.advanceTimersByTime(100));
  expect(close).toHaveBeenCalledOnce();
});

it("passes the focus to a close button and keeps the focused one standing", () => {
  const run = vi.fn();
  function Some({ more }: { more: boolean }) {
    const [gone, setGone] = useState(false);
    return (
      <Toaster label="Notices" closeLabel="Close">
        {!gone && <Toast title="one" close={() => setGone(true)} />}
        <Toast title="two" action={{ label: "Undo", run }} close={() => {}} />
        {more &&
          ["three", "four", "five"].map((title) => (
            <Toast key={title} title={title} close={() => {}} />
          ))}
      </Toaster>
    );
  }
  const { rerender } = render(<Some more={false} />);
  const [first] = screen.getAllByRole("button", { name: "Close" });
  act(() => first.focus());
  fireEvent.keyDown(first, { key: "Escape" });
  const next = screen.getByRole("button", { name: "Close" });
  expect(document.activeElement).toBe(next);

  rerender(<Some more />);

  expect(screen.getByText("two")).toBeDefined();
  expect(document.activeElement).toBe(next);
});

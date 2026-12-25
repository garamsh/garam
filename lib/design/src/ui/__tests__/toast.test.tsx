import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
} from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";

import { Toast, Toaster } from "../toast";

beforeEach(() => {
  vi.useFakeTimers();
});

afterEach(() => {
  vi.useRealTimers();
  cleanup();
});

function stack(...titles: string[]) {
  return (
    <Toaster closeLabel="Close">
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
    <Toaster closeLabel="Close">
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
    <Toaster closeLabel="Close">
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
    <Toaster closeLabel="Close">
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

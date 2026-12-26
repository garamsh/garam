// @vitest-environment jsdom
import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
} from "@testing-library/react";
import { afterEach, describe, expect, test, vi } from "vitest";

import { ManagedChatRow } from "../manage";

afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

const words = {
  more: (name: string) => `Manage ${name}`,
  rename: "Rename",
  archive: "Archive",
  unarchive: "Unarchive",
  select: "Select",
  remove: "Delete",
};

function show() {
  const opened = vi.fn();
  render(
    <ul>
      <ManagedChatRow
        name="Ada"
        words={words}
        rename={vi.fn()}
        archive={vi.fn()}
        remove={vi.fn()}
        select={vi.fn()}
      >
        <button type="button" onClick={opened}>
          row
        </button>
      </ManagedChatRow>
    </ul>,
  );
  return { opened, row: screen.getByRole("button", { name: "row" }) };
}

// jsdom's pointer events carry no pointer type of their own.
function pointer(element: Element, type: string, pointerType: string) {
  const event = new MouseEvent(type, { bubbles: true });
  Object.defineProperty(event, "pointerType", { value: pointerType });
  fireEvent(element, event);
}

describe("a managed chat row", () => {
  test("opens its menu on a right click", () => {
    const { row } = show();

    fireEvent.contextMenu(row);

    expect(screen.getByRole("menuitem", { name: "Delete" })).toBeDefined();
  });

  test("opens its menu on a held finger, whose click is not the row's", () => {
    vi.useFakeTimers();
    const { row, opened } = show();

    pointer(row, "pointerdown", "touch");
    act(() => vi.advanceTimersByTime(600));
    pointer(row, "pointerup", "touch");
    fireEvent.click(row);

    expect(screen.getByRole("menuitem", { name: "Rename" })).toBeDefined();
    expect(opened).not.toHaveBeenCalled();
  });

  test("takes a tap as the row's own", () => {
    vi.useFakeTimers();
    const { row, opened } = show();

    pointer(row, "pointerdown", "touch");
    pointer(row, "pointerup", "touch");
    act(() => vi.advanceTimersByTime(600));
    fireEvent.click(row);

    expect(screen.queryByRole("menu")).toBeNull();
    expect(opened).toHaveBeenCalledTimes(1);
  });
});

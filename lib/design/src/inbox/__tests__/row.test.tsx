import { act, fireEvent, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { ArchiveIcon, CheckIcon, ExternalLinkIcon } from "lucide-react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { InboxListRow, type RowProps } from "../row";

const action = (key: string, label: string, quick: boolean, run = vi.fn()) => ({
  key,
  label,
  icon: { read: CheckIcon, open: ExternalLinkIcon }[key] ?? ArchiveIcon,
  quick,
  run,
});

function show(over: Partial<RowProps> = {}) {
  const read = vi.fn();
  const open = vi.fn();
  render(
    <InboxListRow
      avatar={null}
      title="Quote"
      more="More"
      open={open}
      actions={[
        action("read", "Mark read", true, read),
        action("open", "Open in Cowork", true),
        action("third", "Third", true),
        action("menu", "Only in the menu", false),
      ]}
      {...over}
    />,
  );
  return { read, open };
}

const row = () => screen.getByRole("button", { name: /Quote/ });
const items = () =>
  screen.queryAllByRole("menuitem").map((one) => one.textContent);
const all = ["Mark read", "Open in Cowork", "Third", "Only in the menu"];

afterEach(() => vi.useRealTimers());

describe("a row of the Inbox", () => {
  it("offers two quick buttons and the ⋯", () => {
    show();
    expect(
      screen
        .getAllByRole("button")
        .map((one) => one.getAttribute("aria-label"))
        .filter(Boolean),
    ).toEqual(["Mark read", "Open in Cowork", "More"]);
  });

  it("lists every action on a right click and opens nothing", () => {
    const { open } = show();
    fireEvent.contextMenu(row());
    expect(items()).toEqual(all);
    expect(open).not.toHaveBeenCalled();
  });

  it("does the same from the keyboard", async () => {
    const { read } = show();
    await userEvent.tab();
    expect(document.activeElement).toBe(row());
    await userEvent.tab();
    await userEvent.keyboard("{Enter}");
    expect(read).toHaveBeenCalled();
    screen.getByRole("button", { name: "More" }).focus();
    await userEvent.keyboard("{Enter}");
    expect(items()).toEqual(all);
  });

  it("opens the menu where a finger is held, not the row", () => {
    vi.useFakeTimers();
    const { open } = show();
    // Held on to: the open menu takes the row out of reach by role.
    const held = row();
    fireEvent.pointerDown(held, { pointerType: "touch" });
    act(() => vi.advanceTimersByTime(600));
    fireEvent.pointerUp(held, { pointerType: "touch" });
    fireEvent.click(held, { detail: 1 });
    expect(items()).toEqual(all);
    expect(open).not.toHaveBeenCalled();
  });

  it("takes a finger that moves or lifts early as no hold", () => {
    vi.useFakeTimers();
    const { open } = show();
    fireEvent.pointerDown(row(), {
      pointerType: "touch",
      clientX: 0,
      clientY: 0,
    });
    fireEvent.pointerMove(row(), { clientX: 0, clientY: 40 });
    act(() => vi.advanceTimersByTime(600));
    expect(items()).toEqual([]);
    fireEvent.pointerDown(row(), { pointerType: "touch" });
    fireEvent.pointerUp(row(), { pointerType: "touch" });
    act(() => vi.advanceTimersByTime(600));
    fireEvent.click(row(), { detail: 1 });
    expect(items()).toEqual([]);
    expect(open).toHaveBeenCalledWith(true);
  });

  it("has no menu where it can do nothing but open", () => {
    show({ actions: [] });
    expect(screen.getAllByRole("button")).toHaveLength(1);
  });
});

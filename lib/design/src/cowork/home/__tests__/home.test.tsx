import { act, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { FileTextIcon } from "lucide-react";
import { describe, expect, it, vi } from "vitest";

import { edited } from "../edited";
import { CoworkHome, type HomeWords } from "../home";

const words: HomeWords = {
  empty: "No pages yet",
  untitled: "Untitled",
  justNow: "just now",
  reading: "Reading",
  today: "Today",
  yesterday: "Yesterday",
  week: "Past 7 days",
  earlier: "Earlier",
};

const now = new Date(2026, 11, 24, 12, 0);

const draw = (over: Partial<Parameters<typeof CoworkHome>[0]> = {}) => {
  const go = vi.fn();
  render(
    <CoworkHome
      title="Cowork"
      words={words}
      locale="en"
      now={now}
      rows={[]}
      open={(id, className, children) => (
        <button type="button" className={className} onClick={() => go(id)}>
          {children}
        </button>
      )}
      {...over}
    />,
  );
  return go;
};

describe("edited", () => {
  it.each([
    [new Date(2026, 11, 24, 11, 59, 30), "just now"],
    [new Date(2026, 11, 24, 11, 55), "5 min ago"],
    [new Date(2026, 11, 24, 9, 0), "3 hr ago"],
    [new Date(2026, 11, 23, 23, 0), "yesterday"],
    [new Date(2026, 11, 21, 8, 0), "Monday"],
    [new Date(2026, 11, 15, 8, 0), "Dec 15"],
    [new Date(2025, 11, 15, 8, 0), "Dec 15, 2025"],
  ])("says %s as %s", (at, said) => {
    expect(edited(at.getTime(), now, "en", "just now")).toBe(said);
  });
});
it("counts days in the named time zone", () => {
  // Both are 20 December in UTC; in Seoul the change was a day before.
  const at = "2026-12-20T14:00:00Z";
  const later = new Date("2026-12-20T16:00:00Z");
  expect(edited(at, later, "en", "just now", "UTC")).toBe("2 hr ago");
  expect(edited(at, later, "en", "just now", "Asia/Seoul")).toBe("yesterday");
});

const page = (id: string, title: string, at: Date) => ({
  id,
  icon: FileTextIcon,
  title,
  at: at.getTime(),
});

describe("CoworkHome", () => {
  it("says there is no page", () => {
    draw();
    screen.getByText("No pages yet");
    expect(screen.queryByRole("button")).toBeNull();
  });

  it("puts each page under the day it changed", () => {
    draw({
      rows: [
        page("a", "Now", new Date(2026, 11, 24, 9, 0)),
        page("b", "Night", new Date(2026, 11, 23, 23, 0)),
        page("c", "Week", new Date(2026, 11, 17, 8, 0)),
        page("d", "Old", new Date(2026, 11, 16, 8, 0)),
      ],
    });
    for (const [day, title] of [
      ["Today", "Now"],
      ["Yesterday", "Night"],
      ["Past 7 days", "Week"],
      ["Earlier", "Old"],
    ])
      within(screen.getByRole("region", { name: day })).getByText(title);
  });

  it("names no day without a page", () => {
    draw({ rows: [page("a", "Now", new Date(2026, 11, 24, 9, 0))] });
    expect(screen.getAllByRole("region")).toHaveLength(1);
  });

  it("opens a row that says its page above, its writer and when", async () => {
    const go = draw({
      rows: [
        {
          ...page("a", "Minutes", new Date(2026, 11, 24, 11, 55)),
          parent: "Meetings",
          who: "Sam",
        },
      ],
    });
    const row = screen.getByRole("button");
    for (const said of ["Minutes", "Meetings", "Sam", "5 min ago"])
      within(row).getByText(said);
    await userEvent.click(row);
    expect(go).toHaveBeenCalledWith("a");
  });

  it("puts the latest first however the rows came", () => {
    draw({
      rows: [
        { id: "a", icon: FileTextIcon, title: "Older", at: "2026-12-20" },
        { id: "b", icon: FileTextIcon, title: "Newer", at: "2026-12-22" },
      ],
    });

    expect(screen.getAllByRole("button").map((one) => one.textContent)).toEqual(
      [expect.stringContaining("Newer"), expect.stringContaining("Older")],
    );
  });

  it("offers to look further where an unfinished list holds nothing", async () => {
    const more = vi.fn();
    draw({ rows: [], more: { label: "Find a page", run: more } });

    await userEvent.click(screen.getByRole("button", { name: "Find a page" }));

    expect(more).toHaveBeenCalledOnce();
    expect(screen.queryByText(words.empty)).toBeNull();
  });

  it("offers to look further at the end of an unfinished list with rows", async () => {
    const run = vi.fn();
    draw({
      rows: [{ id: "a", icon: FileTextIcon, title: "Seen", at: now.getTime() }],
      more: { label: "Find a page", run },
    });

    await userEvent.click(screen.getByRole("button", { name: "Find a page" }));

    expect(run).toHaveBeenCalledOnce();
  });

  it("gives the time the room its longest words take, beside who changed it", () => {
    draw({
      rows: [
        {
          ...page("a", "Minutes", new Date(2026, 11, 23, 11, 0)),
          who: "An organization with a long name",
        },
      ],
    });

    // "Wednesday" and "23 min ago" are wider than 3.5rem, and ran into it.
    expect(screen.getByText("yesterday").classList).toContain("min-w-18");
  });

  it("widens the time column of every row where one says its year", () => {
    const row = (id: string, at: string) => ({
      id,
      icon: FileTextIcon,
      title: id,
      at,
    });
    draw({
      rows: [row("New", now.toISOString()), row("Old", "2025-12-18T02:00:00Z")],
    });

    expect(screen.getByText(/2025/).classList).toContain("min-w-28");
    expect(screen.getByText("just now").classList).toContain("min-w-28");
  });

  it("offers to make a page under the line of an empty list", async () => {
    const run = vi.fn();
    draw({ create: { label: "New page", run } });

    const button = screen.getByRole("button", { name: "New page" });
    expect(button.parentElement).toContainElement(
      screen.getByText(words.empty),
    );
    await userEvent.click(button);
    expect(run).toHaveBeenCalledOnce();
  });

  it("waits for nothing once the read failed", () => {
    draw({ rows: undefined, failed: true });

    expect(screen.queryByRole("status")).toBeNull();
    expect(screen.queryByText(words.empty)).toBeNull();
  });

  it("reads again as the reader returns, and makes a page from the bar", async () => {
    const again = vi.fn();
    const run = vi.fn();
    draw({
      rows: [{ id: "a", icon: FileTextIcon, title: "Seen", at: now.getTime() }],
      again,
      create: { label: "New page", run },
    });

    act(() => void window.dispatchEvent(new Event("focus")));
    await userEvent.click(screen.getByRole("button", { name: "New page" }));

    expect(again).toHaveBeenCalledOnce();
    expect(run).toHaveBeenCalledOnce();
  });

  it("moves the times said on as they age", () => {
    vi.useFakeTimers({ now });
    try {
      draw({
        rows: [
          {
            id: "a",
            icon: FileTextIcon,
            title: "Fresh",
            at: now.getTime() - 3 * 60_000,
          },
        ],
      });
      expect(screen.getByRole("button")).toHaveTextContent("3 min ago");

      act(() => void vi.advanceTimersByTime(2 * 60_000));

      expect(screen.getByRole("button")).toHaveTextContent("5 min ago");
    } finally {
      vi.useRealTimers();
    }
  });
});

it("lists the pages with unsaved writing, to open or discard", async () => {
  const drop = vi.fn();
  const go = draw({
    unsaved: {
      title: "Not saved",
      discard: "Discard",
      rows: [{ id: "p", title: "Notes" }],
      drop,
    },
  });
  const list = within(screen.getByRole("region", { name: "Not saved" }));
  await userEvent.click(list.getByRole("button", { name: "Notes" }));
  expect(go).toHaveBeenCalledWith("p");
  await userEvent.click(list.getByRole("button", { name: "Discard" }));
  expect(drop).toHaveBeenCalledWith("p");
});

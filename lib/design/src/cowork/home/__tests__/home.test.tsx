import { render, screen, within } from "@testing-library/react";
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
    [new Date(2026, 11, 24, 11, 55), "5 minutes ago"],
    [new Date(2026, 11, 24, 9, 0), "3 hours ago"],
    [new Date(2026, 11, 23, 23, 0), "yesterday"],
    [new Date(2026, 11, 21, 8, 0), "Monday"],
    [new Date(2026, 11, 15, 8, 0), "December 15"],
    [new Date(2025, 11, 15, 8, 0), "December 15, 2025"],
  ])("says %s as %s", (at, said) => {
    expect(edited(at.getTime(), now, "en", "just now")).toBe(said);
  });
});
it("counts days in the named time zone", () => {
  // Both are 20 December in UTC; in Seoul the change was a day before.
  const at = "2026-12-20T14:00:00Z";
  const later = new Date("2026-12-20T16:00:00Z");
  expect(edited(at, later, "en", "just now", "UTC")).toBe("2 hours ago");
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
    for (const said of ["Minutes", "Meetings", "Sam", "5 minutes ago"])
      within(row).getByText(said);
    await userEvent.click(row);
    expect(go).toHaveBeenCalledWith("a");
  });
});

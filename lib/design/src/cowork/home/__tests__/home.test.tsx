import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { FileTextIcon } from "lucide-react";
import { describe, expect, it, vi } from "vitest";

import { edited } from "../edited";
import { CoworkHome, type HomeWords } from "../home";

const words: HomeWords = {
  newPage: "New page",
  empty: "No pages yet",
  untitled: "Untitled",
  justNow: "just now",
  mySchedule: "My schedule",
  myTodos: "My to-dos",
  reading: "Reading",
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

describe("CoworkHome", () => {
  it("says there is no page and offers one in the middle alone", async () => {
    const newPage = vi.fn();
    draw({ newPage });
    screen.getByText("No pages yet");
    await userEvent.click(screen.getByRole("button", { name: "New page" }));
    expect(newPage).toHaveBeenCalledOnce();
  });

  it("offers no page to who may make none", () => {
    draw();
    expect(screen.queryByRole("button")).toBeNull();
  });

  it("opens a row that says its page above, its writer and when", async () => {
    const go = draw({
      rows: [
        {
          id: "a",
          icon: FileTextIcon,
          title: "Minutes",
          parent: "Meetings",
          who: "Sam",
          at: new Date(2026, 11, 24, 11, 55).getTime(),
        },
      ],
    });
    const row = screen.getByRole("button");
    for (const said of ["Minutes", "Meetings", "Sam", "5 minutes ago"])
      within(row).getByText(said);
    await userEvent.click(row);
    expect(go).toHaveBeenCalledWith("a");
  });

  it("draws a card only for what the reader has", () => {
    draw({
      schedule: [{ id: "s", when: "Wed 14:00", title: "Weekly", aside: "" }],
    });
    screen.getByRole("region", { name: "My schedule" });
    expect(screen.queryByRole("region", { name: "My to-dos" })).toBeNull();
    expect(screen.queryByText("No pages yet")).toBeNull();
  });
});

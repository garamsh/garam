// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, test, vi } from "vitest";

import type { Work } from "../../chat/work";
import { BotsProvider } from "../env";
import { BotsTable, type Row } from "../table";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

const work = (id: string, over: Partial<Work> = {}): Work => ({
  id,
  name: id,
  state: "running",
  startedAt: new Date().toISOString(),
  ...over,
});

const env = {
  t: (word: string, values?: Record<string, string | number>) =>
    values?.count === undefined ? word : `${word} ${values.count}`,
};

const element = (all: Work[], chosen?: string) => {
  const row: Row = {
    id: "b1",
    name: "Roa",
    avatar: null,
    dot: null,
    word: "Working",
    ai: "Opus",
    works: { all, say: (word) => word, time: (at) => at },
  };
  return (
    <BotsProvider env={env}>
      <BotsTable groups={[{ label: "Mine", rows: [row] }]} chosen={chosen} />
    </BotsProvider>
  );
};

const table = (all: Work[], chosen?: string) => render(element(all, chosen));

const two = () => [work("Plan the week"), work("Answer the lease")];
const fold = () => screen.getByRole("button", { name: "bots.worksFold 2" });
const count = () => screen.getByRole("button", { name: "bots.works 2" });

// A window of the given width, for the two widths the table asks about.
const wide = (pixels: number) =>
  vi.stubGlobal("matchMedia", (query: string) => ({
    matches: pixels / 16 <= Number(/([\d.]+)rem/.exec(query)![1]),
    addEventListener: () => {},
    removeEventListener: () => {},
  }));

// The column a cell stands in, counting what those before it span.
const column = (cell: HTMLTableCellElement) => {
  let at = 0;
  for (const one of (cell.parentElement as HTMLTableRowElement).cells) {
    if (one === cell) return at;
    at += one.colSpan;
  }
  return -1;
};

describe("a bot's works in the table", () => {
  test("opens as many rows as the number says, and folds them", () => {
    table(two());
    expect(count().textContent).toBe("2");
    expect(count().getAttribute("aria-expanded")).toBe("false");
    expect(screen.queryByText("Plan the week")).toBeNull();
    fireEvent.click(count());
    expect(fold().getAttribute("aria-expanded")).toBe("true");
    const rows = fold().getAttribute("aria-controls")!.split(" ");
    expect(rows.map((id) => document.getElementById(id)?.textContent)).toEqual([
      expect.stringContaining("Plan the week"),
      expect.stringContaining("Answer the lease"),
    ]);
  });

  test("has no number for one running and no other", () => {
    table([work("Plan the week")]);
    expect(screen.queryByRole("button", { name: /bots.works/ })).toBeNull();
  });

  test("comes back folded after its number left", () => {
    const view = table(two());
    fireEvent.click(count());
    view.rerender(element([]));
    view.rerender(element(two()));
    expect(screen.queryByText("Plan the week")).toBeNull();
    expect(count().getAttribute("aria-expanded")).toBe("false");
  });

  test("lines the time of a row up with the AI column", () => {
    table([
      work("Plan the week"),
      work("Move the tasks", {
        state: "done",
        endedAt: new Date().toISOString(),
      }),
    ]);
    fireEvent.click(count());
    const head = screen
      .getByRole("button", { name: "bots.ai" })
      .closest("th") as HTMLTableCellElement;
    // The name's cell says the time too, for what reads the row aloud.
    const time = screen
      .getAllByText("work.endedAt")
      .find((said) => said.closest("[aria-hidden]"))!
      .closest("td")!;
    expect(column(time)).toBe(column(head));
  });

  test.each([
    ["wide with a profile open", 1440, "b1", 5],
    ["narrow with a profile open", 1000, "b1", 3],
    ["narrow", 1000, undefined, 4],
  ])("spans only the columns drawn where %s", (_, pixels, chosen, columns) => {
    wide(pixels);
    table(two(), chosen);
    fireEvent.click(count());
    const [head, label, line] = screen.getAllByRole("row");
    expect((label.firstChild as HTMLTableCellElement).colSpan).toBe(columns);
    expect(head.childElementCount).toBe(columns);
    expect(line.childElementCount).toBe(columns);
  });

  test("runs no second's clock where nothing runs", () => {
    const every = vi.spyOn(window, "setInterval");
    table([
      work("Move the tasks", {
        state: "done",
        endedAt: new Date().toISOString(),
      }),
    ]);
    expect(every.mock.calls.map(([, ms]) => ms)).not.toContain(1000);
  });
});

test("does not read a work's time as the bot's AI", () => {
  const waiting = work("Sum the refunds", {
    state: "done",
    endedAt: new Date().toISOString(),
  });
  table([work("Plan the week"), waiting]);
  fireEvent.click(count());
  const row = screen.getByText("Sum the refunds").closest("tr")!;
  const time = row.querySelector("[aria-hidden] > .tabular-nums")!;
  // Drawn in the AI's column, and heard after the name instead.
  expect(time.textContent).toBe("work.endedAt");
  expect(screen.getByText("Sum the refunds").parentElement?.textContent).toBe(
    "Sum the refundswork.endedAt",
  );
});

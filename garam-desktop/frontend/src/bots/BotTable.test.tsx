import { ListingState } from "../core/place";
import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, test, vi } from "vitest";

import { type BotRow, BotTable } from "./BotTable";
import type { Bot } from "../core/place";

afterEach(cleanup);

const bot = (name: string, stopped = false) =>
  ({ name, stopped, stopping: false }) as unknown as Bot;

const row = (name: string, stopped = false): BotRow => ({
  id: name,
  name,
  avatar: name,
  word: stopped ? "Paused" : "Ready",
  dot: null,
  ai: "Anthropic · Opus 5.5",
  bot: bot(name, stopped),
});

const core = {
  start: vi.fn(async () => ({ notReconnected: false })),
  daemonStatus: () => new Promise<never>(() => {}),
  stop: vi.fn(async () => ({ afterCurrentUnsupported: false })),
};

const table = (rows: BotRow[], choose = vi.fn(), chosen?: string) => (
  <BotTable
    title="Bots"
    held={{ org: "", screen: "bots" }}
    rows={rows}
    chosen={chosen}
    choose={choose}
    core={core}
    changed={() => {}}
    remove={() => {}}
  />
);

const box = (name: string) =>
  screen.getByRole<HTMLInputElement>("checkbox", { name });

test("a bot picked, gone and made again under its name comes back unpicked", () => {
  const { rerender } = render(table([row("a"), row("b")]));
  fireEvent.click(box("Choose a"));
  expect(box("Choose a").checked).toBe(true);

  rerender(table([row("b")]));
  rerender(table([row("a"), row("b")]));

  expect(box("Choose a").checked).toBe(false);
  expect(screen.queryByRole("toolbar")).toBeNull();
});

test("Choose all says some are picked, and a new choice drops the last failures", async () => {
  const stop = vi.fn(async () => {
    throw new Error("no room");
  });
  render(
    <BotTable
      title="Bots"
      held={{ org: "", screen: "bots" }}
      rows={[row("a"), row("b")]}
      choose={() => {}}
      core={{ ...core, stop }}
      changed={() => {}}
      remove={() => {}}
    />,
  );
  const all = box("Choose all");
  expect(all.indeterminate).toBe(false);

  fireEvent.click(box("Choose a"));
  expect(all.indeterminate).toBe(true);
  expect(all.checked).toBe(false);
  fireEvent.click(box("Choose b"));
  expect(all.indeterminate).toBe(false);
  expect(all.checked).toBe(true);

  await act(async () =>
    fireEvent.click(screen.getByRole("button", { name: "Pause" })),
  );
  expect(screen.getAllByRole("alert")).toHaveLength(2);
  fireEvent.click(box("Choose b"));
  expect(screen.queryByRole("alert")).toBeNull();
});

test("says of a bot that started that it was not reconnected", async () => {
  const start = vi.fn(async () => ({ notReconnected: true }));
  render(
    <BotTable
      title="Bots"
      held={{ org: "", screen: "bots" }}
      rows={[row("a", true)]}
      choose={() => {}}
      core={{ ...core, start }}
      remove={() => {}}
      changed={() => {}}
    />,
  );
  fireEvent.click(box("Choose a"));

  await act(async () =>
    fireEvent.click(screen.getByRole("button", { name: "Start" })),
  );

  expect(screen.getByRole("alert").textContent).toContain(
    "not reconnected to its organization",
  );
});

test("Tab stops once on each row's name, Space picks and Enter opens", async () => {
  const user = userEvent.setup();
  const choose = vi.fn();
  render(table([row("a"), row("b")], choose));

  // The list folded under the menu opens the same profiles, and is no
  // second stop.
  const order: string[] = [];
  for (let at = 0; at < 10; at++) {
    await user.tab();
    order.push(
      document.activeElement?.getAttribute("aria-label") ??
        document.activeElement?.textContent ??
        "",
    );
  }
  // Each column's sort comes before the rows.
  expect(order).toEqual([
    "Choose all",
    "Name",
    "Doing",
    "AI",
    "Runs on",
    "Choose a",
    "a",
    "Menu of a",
    "Choose b",
    "b",
  ]);

  await user.tab({ shift: true });
  expect(document.activeElement).toBe(box("Choose b"));
  await user.keyboard(" ");
  expect(box("Choose b").checked).toBe(true);
  expect(
    screen.getByRole("toolbar", { name: "1 chosen" }).textContent,
  ).toContain("1 chosen");

  await user.tab();
  await user.keyboard("{Enter}");
  expect(choose).toHaveBeenCalledWith("b");
});

test("the row whose profile is open is marked in the table", () => {
  render(table([row("a"), row("b")], vi.fn(), "b"));

  const marked = within(screen.getByRole("table"))
    .getAllByRole("button")
    .filter((one) => one.getAttribute("aria-current"));
  expect(marked.map((one) => one.textContent)).toEqual(["b"]);
});

test("a row's ⋯ and a right click on it open one menu, which pauses or deletes that bot", async () => {
  const user = userEvent.setup();
  const stop = vi.fn(async () => ({ afterCurrentUnsupported: false }));
  const remove = vi.fn();
  render(
    <BotTable
      title="Bots"
      held={{ org: "", screen: "bots" }}
      rows={[row("a"), row("b", true)]}
      choose={() => {}}
      core={{ ...core, stop }}
      changed={() => {}}
      remove={remove}
    />,
  );
  const items = () =>
    screen.getAllByRole("menuitem").map((item) => item.textContent);

  await user.click(screen.getByRole("button", { name: "Menu of a" }));
  expect(items()).toEqual(["Pause", "Delete"]);
  await user.click(screen.getByRole("menuitem", { name: "Pause" }));
  expect(stop).toHaveBeenCalledWith("a", expect.anything());

  fireEvent.contextMenu(screen.getByRole("row", { name: /^Choose b/ }));
  expect(items()).toEqual(["Start", "Delete"]);
  await user.click(screen.getByRole("menuitem", { name: "Delete" }));
  expect(remove).toHaveBeenCalledWith(expect.objectContaining({ name: "b" }));
});

test("a bot without isolation is marked in its row", async () => {
  const daemonStatus = async () => ({
    state: ListingState.ListingRead,
    status: { unisolated: ["b"] },
  });
  render(
    <BotTable
      title="Bots"
      held={{ org: "", screen: "bots" }}
      rows={[row("a"), row("b")]}
      choose={vi.fn()}
      core={{ ...core, daemonStatus: daemonStatus as never }}
      changed={() => {}}
      remove={() => {}}
    />,
  );

  const mark = await screen.findByText("Not isolated");

  expect(mark.closest("tr")?.textContent).toContain("b");
  expect(screen.getAllByText("Not isolated")).toHaveLength(1);
});

import { cleanup, render, screen, within } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";

import type { Process } from "./hub";
import { flowColumns, ProcessFlow } from "./ProcessFlow";

afterEach(cleanup);

const process = (id: string, next: string[] | null = null): Process => ({
  id,
  product: "p1",
  name: id.toUpperCase(),
  owner: "crew",
  next,
});

const names = (columns: Process[][]) =>
  columns.map((column) => column.map(({ id }) => id));

test("puts a chain one process to a column, first to final", () => {
  expect(
    names(
      flowColumns([process("c"), process("b", ["c"]), process("a", ["b"])]),
    ),
  ).toEqual([["a"], ["b"], ["c"]]);
});

test("fans a branch into one column and keeps a loop back in its place", () => {
  expect(
    names(
      flowColumns([
        process("a", ["b", "c"]),
        process("b"),
        process("c", ["d"]),
        process("d", ["a"]),
      ]),
    ),
  ).toEqual([["a"], ["b", "c"], ["d"]]);
});

test("starts a cycle no process leads into from its first process", () => {
  expect(
    names(flowColumns([process("a", ["b"]), process("b", ["a"])])),
  ).toEqual([["a"], ["b"]]);
});

test("shows each step's processes with their owner and what follows", () => {
  render(
    <ProcessFlow
      processes={[process("a", ["b", "c"]), process("b"), process("c")]}
      items={[]}
      names={(id) => (id === "crew" ? "Crew" : id)}
      openItem={() => {}}
      newItem={() => {}}
      change={() => {}}
      remove={() => {}}
    />,
  );

  const steps = within(screen.getByRole("list", { name: "Flow" })).getAllByRole(
    "listitem",
  );
  expect(
    steps.map((step) =>
      within(step)
        .getAllByRole("region")
        .map((box) => box.getAttribute("aria-label")),
    ),
  ).toEqual([["A"], ["B", "C"]]);
  const a = screen.getByRole("region", { name: "A" });
  expect(within(a).getByText("Owner: Crew")).toBeDefined();
  expect(within(a).getByText("Then: B, C")).toBeDefined();
  expect(
    within(screen.getByRole("region", { name: "B" })).getByText("Final"),
  ).toBeDefined();
});

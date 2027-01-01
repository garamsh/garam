import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { LeftWork } from "./LeftWork";

afterEach(cleanup);

const ITEMS = [
  { id: "a", worker: "Photos", bytes: 240e6 },
  { id: "b", worker: "Menu", bytes: 12e6 },
];

const press = (name: string) =>
  fireEvent.click(screen.getByRole("button", { name }));

test("nothing is removed before the dialog is answered", () => {
  const remove = vi.fn(async () => {});
  render(<LeftWork items={ITEMS} remove={remove} />);

  press("Delete what Photos left");
  expect(screen.getByRole("alertdialog").textContent).toContain("240\u00a0MB");
  press("Cancel");

  expect(screen.queryByRole("alertdialog")).toBeNull();
  expect(remove).not.toHaveBeenCalled();
});

test("a confirmed delete removes the one that was asked about", async () => {
  const remove = vi.fn(async () => {});
  render(<LeftWork items={ITEMS} remove={remove} />);

  press("Delete what Menu left");
  press("Delete");

  expect(remove).toHaveBeenCalledExactlyOnceWith("b");
  await waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull());
});

test("a delete that failed says so", async () => {
  render(
    <LeftWork
      items={ITEMS}
      remove={async () => {
        throw new Error("refused");
      }}
    />,
  );

  press("Delete what Menu left");
  press("Delete");

  await screen.findByRole("alert");
});

test("work under a megabyte is not said to be none", () => {
  render(
    <LeftWork
      items={[
        { id: "a", worker: "Photos", bytes: 12_500 },
        { id: "b", worker: "Menu", bytes: 20 },
        { id: "c", worker: "Notes", bytes: 999_999 },
      ]}
      remove={async () => {}}
    />,
  );

  const rows = screen.getAllByRole("listitem").map((row) => row.textContent);
  expect(rows[0]).toContain("12\u00a0KB");
  expect(rows[1]).toContain("1\u00a0KB");
  expect(rows[2]).toContain("999\u00a0KB");
});

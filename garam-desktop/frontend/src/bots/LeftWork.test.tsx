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

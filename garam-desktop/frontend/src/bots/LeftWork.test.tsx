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

const look = async (id: string) => ({
  bytes: ITEMS.find((item) => item.id === id)?.bytes ?? 0,
  unknown: false,
  checked: `seen-${id}`,
});

const press = (name: string) =>
  fireEvent.click(screen.getByRole("button", { name }));

test("nothing is removed before the dialog is answered", async () => {
  const remove = vi.fn(async () => {});
  render(<LeftWork items={ITEMS} look={look} remove={remove} />);

  press("Delete what Photos left");
  await screen.findByRole("alertdialog");
  expect(screen.getByRole("alertdialog").textContent).toContain("240\u00a0MB");
  press("Cancel");

  expect(screen.queryByRole("alertdialog")).toBeNull();
  expect(remove).not.toHaveBeenCalled();
});

test("a confirmed delete removes the one that was asked about", async () => {
  const remove = vi.fn(async () => {});
  render(<LeftWork items={ITEMS} look={look} remove={remove} />);

  press("Delete what Menu left");
  await screen.findByRole("alertdialog");
  press("Delete");

  expect(remove).toHaveBeenCalledExactlyOnceWith("b", "seen-b");
  await waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull());
});

test("a delete that failed says so", async () => {
  render(
    <LeftWork
      items={ITEMS}
      look={look}
      remove={async () => {
        throw new Error("refused");
      }}
    />,
  );

  press("Delete what Menu left");
  await screen.findByRole("alertdialog");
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
      look={look}
      remove={async () => {}}
    />,
  );

  const rows = screen.getAllByRole("listitem").map((row) => row.textContent);
  expect(rows[0]).toContain("12\u00a0KB");
  expect(rows[1]).toContain("1\u00a0KB");
  expect(rows[2]).toContain("999\u00a0KB");
});

test("the size asked about is the one just looked at", async () => {
  render(
    <LeftWork
      items={ITEMS}
      look={async () => ({ bytes: 500e6, unknown: true, checked: "c" })}
      remove={async () => {}}
    />,
  );

  press("Delete what Photos left");
  const dialog = await screen.findByRole("alertdialog");
  expect(dialog.textContent).toContain("more than 500\u00a0MB");
});

test("what could not be read is not asked about", async () => {
  const remove = vi.fn(async () => {});
  render(
    <LeftWork
      items={[{ id: "a", worker: "Photos" }]}
      look={async () => ({ bytes: 0, unknown: true, checked: "" })}
      remove={remove}
    />,
  );
  expect(screen.getByRole("listitem").textContent).toContain("Unknown");

  press("Delete what Photos left");

  expect((await screen.findByRole("alert")).textContent).toContain(
    "could not be read",
  );
  expect(screen.queryByRole("alertdialog")).toBeNull();
  expect(remove).not.toHaveBeenCalled();
});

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

const DAY = { since: "2027-01-02T12:00:00Z", unread: false };
const open = async () => {};

const ITEMS = [
  { id: "a", worker: "Photos", bytes: 240e6, ...DAY },
  { id: "b", worker: "Menu", bytes: 12e6, ...DAY },
];

const look = async (id: string) => ({
  bytes: ITEMS.find((item) => item.id === id)?.bytes ?? 0,
  unknown: false,
  unsaved: 0,
  checked: `seen-${id}`,
});

const press = (name: string) =>
  fireEvent.click(screen.getByRole("button", { name }));

test("nothing is removed before the dialog is answered", async () => {
  const remove = vi.fn(async () => {});
  render(<LeftWork open={open} items={ITEMS} look={look} remove={remove} />);

  press("Delete what Photos left");
  await screen.findByRole("alertdialog");
  expect(screen.getByRole("alertdialog").textContent).toContain("240\u00a0MB");
  press("Cancel");

  expect(screen.queryByRole("alertdialog")).toBeNull();
  expect(remove).not.toHaveBeenCalled();
});

test("a confirmed delete removes the one that was asked about", async () => {
  const remove = vi.fn(async () => {});
  render(<LeftWork open={open} items={ITEMS} look={look} remove={remove} />);

  press("Delete what Menu left");
  await screen.findByRole("alertdialog");
  press("Delete");

  expect(remove).toHaveBeenCalledExactlyOnceWith("b", "seen-b");
  await waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull());
});

test("a delete that failed says so", async () => {
  render(
    <LeftWork
      open={open}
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
      open={open}
      items={[
        { id: "a", worker: "Photos", bytes: 12_500, ...DAY },
        { id: "b", worker: "Menu", bytes: 20, ...DAY },
        { id: "c", worker: "Notes", bytes: 999_999, ...DAY },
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
      open={open}
      items={ITEMS}
      look={async () => ({
        bytes: 500e6,
        unknown: true,
        unsaved: 0,
        checked: "c",
      })}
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
      open={open}
      items={[{ id: "a", worker: "Photos", ...DAY }]}
      look={async () => ({ bytes: 0, unknown: true, unsaved: 0, checked: "" })}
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

test("each says when it goes, and one whose day has passed does not", () => {
  render(
    <LeftWork
      items={[
        { id: "a", worker: "A", ...DAY, removes: "2999-03-09T12:00:00Z" },
        { id: "b", worker: "B", ...DAY, removes: "2001-03-09T12:00:00Z" },
        { id: "c", worker: "C", ...DAY, unread: true },
      ]}
      look={look}
      open={open}
      remove={async () => {}}
    />,
  );

  const [a, b, c] = screen
    .getAllByRole("listitem")
    .map((row) => row.textContent ?? "");
  expect(a).toContain("Left on Jan 2");
  expect(a).toContain("removed on Mar 9");
  expect(b).toContain("kept until you delete it");
  expect(b).not.toContain("removed on");
  expect(c).not.toContain("kept until");
});

test("opens the folder of the one pressed, and says where it could not", async () => {
  const opened = vi.fn(async () => {
    throw new Error("refused");
  });
  render(
    <LeftWork
      items={ITEMS}
      look={look}
      open={opened}
      remove={async () => {}}
    />,
  );

  press("Open the folder Menu left");

  expect(opened).toHaveBeenCalledExactlyOnceWith("b");
  expect((await screen.findByRole("alert")).textContent).toContain(
    "folder was not opened",
  );
});

test("says that unsaved repositories go too", async () => {
  render(
    <LeftWork
      items={ITEMS}
      look={async () => ({
        bytes: 1e6,
        unknown: false,
        unsaved: 2,
        checked: "c",
      })}
      open={open}
      remove={async () => {}}
    />,
  );

  press("Delete what Photos left");

  expect((await screen.findByRole("alertdialog")).textContent).toContain(
    "not confirmed saved are deleted with it: 2.",
  );
});

import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { Cowork } from "./Cowork";
import { coworkNode, fakeCowork } from "./stubCowork";
import type { Sheet } from "./coworkCore";

afterEach(cleanup);

// Opens the page at the end of `paths`, a page at the top unless the
// path says otherwise.
async function open(
  paths: string[],
  over: (space: ReturnType<typeof fakeCowork>) => void = () => {},
) {
  const space = fakeCowork(paths.map((path) => coworkNode(path)));
  over(space);
  render(
    <Cowork
      openLink={vi.fn()}
      account="grn:user:sam"
      core={{ coworkSpace: () => space }}
      space="acme"
      title="Acme"
    />,
  );
  const tree = within(await screen.findByRole("tree"));
  const names = paths[paths.length - 1].split("/");
  for (const above of names.slice(0, -1))
    fireEvent.keyDown(
      await tree.findByRole("treeitem", { name: new RegExp(above) }),
      { key: "ArrowRight" },
    );
  fireEvent.click(await tree.findByText(names[names.length - 1]));
  await screen.findByRole("textbox", { name: /title/i });
  return space;
}

// Picks an entry of the menu on a property's name.
async function choose(property: string, entry: string) {
  fireEvent.pointerDown(await screen.findByRole("button", { name: property }), {
    button: 0,
    ctrlKey: false,
  });
  fireEvent.click(await screen.findByRole("menuitem", { name: entry }));
}

async function add(name: string) {
  fireEvent.click(await screen.findByRole("button", { name: /Add property/ }));
  const box = await screen.findByRole("textbox", { name: "Property name" });
  fireEvent.change(box, { target: { value: name } });
  fireEvent.keyDown(box, { key: "Enter" });
}

test("a page at the top takes a property for itself and not its children", async () => {
  const space = await open(["Plans"]);
  const write = vi.spyOn(space.pages, "setSheet");

  await add("Budget");

  await waitFor(() => expect(write).toHaveBeenCalled());
  const [of, sheet] = write.mock.calls[0];
  expect(of).toBe("n-Plans");
  expect(sheet.ownProperties).toMatchObject([{ name: "Budget" }]);
  expect(sheet.properties ?? []).toEqual([]);
  expect(await screen.findByText("Budget")).toBeTruthy();
});

test("a page under another adds the property to what its parent defines", async () => {
  const space = await open(["Plans", "Plans/Kickoff"]);
  const write = vi.spyOn(space.pages, "setSheet");

  await add("Budget");

  await waitFor(() => expect(write).toHaveBeenCalled());
  const [of, sheet] = write.mock.calls[0];
  expect(of).toBe("n-Plans");
  expect(sheet.properties).toMatchObject([{ name: "Budget" }]);
  expect(sheet.ownProperties).toEqual([]);
});

test("a page at the top is offered none where no list of its own is answered", async () => {
  await open(["Plans"], (space) => {
    const { get, list } = space.pages;
    const without = <T extends { sheet: object }>(page: T) => {
      const { ownProperties: _, ...sheet } = page.sheet as Sheet;
      return { ...page, sheet };
    };
    space.pages.get = async (id) => without(await get(id));
    space.pages.list = async (inTrash) => {
      const read = await list(inTrash);
      return { ...read, pages: read.pages.map(without) };
    };
  });

  await screen.findByRole("textbox", { name: "Title" });
  expect(screen.queryByRole("button", { name: /Add property/ })).toBeNull();
});

test("a property of the page's own is renamed and removed on the page", async () => {
  const space = await open(["Plans"]);
  await add("Budget");
  await screen.findByRole("button", { name: "Budget" });
  const write = vi.spyOn(space.pages, "setSheet");

  await choose("Budget", "Rename");
  const box = await screen.findByRole("textbox", { name: "Rename" });
  fireEvent.change(box, { target: { value: "Cost" } });
  fireEvent.keyDown(box, { key: "Enter" });

  await waitFor(() => expect(write).toHaveBeenCalled());
  expect(write.mock.calls[0][1].ownProperties).toMatchObject([
    { name: "Cost" },
  ]);
  expect(write.mock.calls[0][1].properties).toEqual([]);

  await choose("Cost", "Remove property");

  await waitFor(() => expect(write).toHaveBeenCalledTimes(2));
  expect(write.mock.calls[1][1].ownProperties).toEqual([]);
});

test("an option typed on a property of the page's own is kept on the page", async () => {
  const space = await open(["Plans"]);
  await add("Tag");
  await screen.findByRole("button", { name: "Tag" });
  const write = vi.spyOn(space.pages, "setSheet");

  const row = document.querySelector<HTMLElement>('[data-prop="own-1"]')!;
  fireEvent.pointerDown(within(row).getByRole("button"), {
    button: 0,
    ctrlKey: false,
  });
  const box = await screen.findByPlaceholderText("Tag");
  fireEvent.change(box, { target: { value: "Blocked" } });
  fireEvent.keyDown(box, { key: "Enter" });

  await waitFor(() => expect(write).toHaveBeenCalled());
  const [of, sheet] = write.mock.calls[0];
  expect(of).toBe("n-Plans");
  expect(JSON.stringify(sheet.ownProperties)).toContain("Blocked");
});

test("a copy of a page has its own properties", async () => {
  const space = await open(["Plans"]);
  await add("Budget");
  await screen.findByText("Budget");
  await space.pages.setValues("n-Plans", { "own-1": "ten" });
  const write = vi.spyOn(space.pages, "setSheet");
  const values = vi.spyOn(space.pages, "setValues");

  fireEvent.pointerDown(await screen.findByRole("button", { name: /^More/ }), {
    button: 0,
    ctrlKey: false,
  });
  fireEvent.click(await screen.findByRole("menuitem", { name: /Duplicate/ }));

  await waitFor(() => expect(write).toHaveBeenCalled());
  const [of, sheet] = write.mock.calls[0];
  expect(of).not.toBe("n-Plans");
  expect(sheet.ownProperties).toMatchObject([{ name: "Budget" }]);
  await waitFor(() =>
    expect(values).toHaveBeenCalledWith(of, { "own-1": "ten" }),
  );
});

test("a person who only views a page is offered no property to add", async () => {
  await open(["Plans"], (space) => {
    const { get, list } = space.pages;
    space.pages.get = async (id) => ({ ...(await get(id)), role: "view" });
    space.pages.list = async (inTrash) => {
      const read = await list(inTrash);
      const pages = read.pages.map((p) => ({ ...p, role: "view" as const }));
      return { ...read, pages };
    };
  });

  const title = await screen.findByRole("textbox", { name: "Title" });
  await waitFor(() => expect(title.getAttribute("aria-readonly")).toBe("true"));
  expect(screen.queryByRole("button", { name: /Add property/ })).toBeNull();
});

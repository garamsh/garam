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
  expect(sheet.ownProperties).toBeUndefined();
});

test("a server that keeps no properties of a page's own is said so", async () => {
  await open(["Plans"], (space) => {
    const setSheet = space.pages.setSheet;
    space.pages.setSheet = (id, { ownProperties: _, ...sheet }, version) =>
      setSheet(id, sheet as never, version);
  });

  await add("Budget");

  expect(
    await screen.findByText(/does not keep a page’s own properties yet/),
  ).toBeTruthy();
});

test("a copy of a page has its own properties", async () => {
  const space = await open(["Plans"]);
  await add("Budget");
  await screen.findByText("Budget");
  const write = vi.spyOn(space.pages, "setSheet");

  fireEvent.pointerDown(await screen.findByRole("button", { name: /^More/ }), {
    button: 0,
    ctrlKey: false,
  });
  fireEvent.click(await screen.findByRole("menuitem", { name: /Duplicate/ }));

  await waitFor(() => expect(write).toHaveBeenCalled());
  const [of, sheet] = write.mock.calls[0];
  expect(of).not.toBe("n-Plans");
  expect(sheet.ownProperties).toMatchObject([{ name: "Budget" }]);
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

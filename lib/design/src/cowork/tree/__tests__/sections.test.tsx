import { fireEvent, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

import { byId, makePage, mount } from "../../../testing/cowork";
import { PageTree } from "../page-tree";
import { type MenuOrder, placeSection, shownSections } from "../sections";

const pages = byId(
  makePage("one", { title: "One", folder: true, order: 1 }),
  makePage("two", { title: "Two", folder: true, order: 2 }),
  makePage("in", { title: "Inside", parent: "two", order: 1 }),
  makePage("loose", { title: "Loose", order: 3 }),
);

const menu = (over: Partial<MenuOrder> = {}): MenuOrder => ({
  order: [],
  collapsed: [],
  hidden: [],
  ...over,
});

function tree(
  over: {
    menu?: MenuOrder;
    current?: string | null;
    mayCreate?: boolean;
    role?: "view" | "edit";
  } = {},
) {
  const calls = {
    onMenu: vi.fn(),
    onMove: vi.fn(),
    onNewPage: vi.fn(),
    onNewTop: vi.fn(),
    onNewFolder: vi.fn(),
  };
  mount(
    <PageTree
      pages={pages}
      current={over.current ?? null}
      roleOn={() => over.role ?? "edit"}
      rules={{ owner: "me", orgDefault: "edit" }}
      onOpen={() => {}}
      onNewPage={calls.onNewPage}
      onMove={calls.onMove}
      sections={{
        menu: over.menu ?? menu(),
        onMenu: calls.onMenu,
        mayCreate: over.mayCreate ?? true,
        onNewTop: calls.onNewTop,
        onNewFolder: calls.onNewFolder,
      }}
    />,
  );
  return calls;
}

const rows = () =>
  screen.getAllByRole("treeitem").map((r) => r.getAttribute("data-tree-row"));
const head = (name: string) =>
  screen.getByRole("treeitem", { name: new RegExp(name) });

describe("the menu's parts", () => {
  it("stands each folder at the top as a part, in the person's order", () => {
    tree({ menu: menu({ order: ["two", "gone"] }) });
    expect(rows()).toEqual(["two", "in", "one", "", "loose"]);
  });

  it("leaves a hidden folder out unless the page open is in it", () => {
    const hidden = menu({ hidden: ["two"] });
    expect(shownSections(pages, hidden, null).shown.map((p) => p.id)).toEqual([
      "one",
    ]);
    expect(shownSections(pages, hidden, "in").shown.map((p) => p.id)).toEqual([
      "one",
      "two",
    ]);
  });

  it("brings a hidden folder back", () => {
    const calls = tree({ menu: menu({ hidden: ["two"] }) });
    fireEvent.click(
      screen.getByRole("button", { name: "section.hidden count=1" }),
    );
    fireEvent.click(
      screen.getByRole("button", { name: "section.show name=Two" }),
    );
    expect(calls.onMenu).toHaveBeenCalledWith({ hidden: [] });
  });

  it("orders a part by Alt Shift and an arrow, moving no page", () => {
    const calls = tree();
    fireEvent.keyDown(head("Two"), {
      key: "ArrowUp",
      altKey: true,
      shiftKey: true,
    });
    expect(calls.onMenu).toHaveBeenCalledWith({ order: ["two", "one"] });
    expect(calls.onMove).not.toHaveBeenCalled();
  });

  it("folds a part with Left, keeping it for the person", () => {
    const calls = tree();
    fireEvent.keyDown(head("Two"), { key: "ArrowLeft" });
    expect(calls.onMenu).toHaveBeenCalledWith({ collapsed: ["two"] });
  });

  it("holds nothing in the tree that no item of it holds", () => {
    tree();
    const loose = screen.getByRole("tree").querySelectorAll("button");
    expect(loose.length).toBeGreaterThan(0);
    for (const button of loose)
      expect(button.closest("[role=treeitem]")).not.toBeNull();
  });

  it("walks through the line over the loose pages", () => {
    tree();
    const pagesLine = head("^pages$");
    pagesLine.focus();
    fireEvent.keyDown(pagesLine, { key: "ArrowDown" });
    expect(document.activeElement?.getAttribute("data-tree-row")).toBe("loose");
  });

  it("draws no + where nothing may be made", () => {
    tree({ mayCreate: false, role: "view" });
    expect(screen.queryByRole("button", { name: "make" })).toBeNull();
    expect(
      screen.queryByRole("button", { name: "section.newPage" }),
    ).toBeNull();
    expect(screen.queryByRole("button", { name: "newFolder" })).toBeNull();
  });

  it("makes a page at the top from Pages and a folder from the foot", () => {
    const calls = tree();
    fireEvent.click(screen.getByRole("button", { name: "section.newPage" }));
    fireEvent.click(screen.getByRole("button", { name: "newFolder" }));
    expect(calls.onNewTop).toHaveBeenCalled();
    expect(calls.onNewFolder).toHaveBeenCalledWith(null);
  });
});

describe("placing a part", () => {
  it("puts it before the one named, last where none is", () => {
    expect(placeSection(["a", "b", "c"], "c", "a")).toEqual(["c", "a", "b"]);
    expect(placeSection(["a", "b", "c"], "a", null)).toEqual(["b", "c", "a"]);
  });
});

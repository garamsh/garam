import { fireEvent, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";

import { byId, makePage, mount } from "../../../testing/cowork";
import { memoryFiles } from "../../../testing/files";
import { sendToFolder } from "../../files/folder-uploads";
import type { FilePort } from "../../files/port";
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
    files?: FilePort;
    heading?: string;
  } = {},
) {
  const calls = {
    onMenu: vi.fn(),
    onMove: vi.fn(),
    onNewPage: vi.fn(),
    onNewTop: vi.fn(),
    onNewFolder: vi.fn(),
    onFiles: vi.fn(),
  };
  const { container } = mount(
    <PageTree
      pages={pages}
      current={over.current ?? null}
      roleOn={() => over.role ?? "edit"}
      rules={{ owner: "me", orgDefault: "edit" }}
      onOpen={() => {}}
      onNewPage={calls.onNewPage}
      onMove={calls.onMove}
      onFiles={over.files && calls.onFiles}
      sections={{
        menu: over.menu ?? menu(),
        onMenu: calls.onMenu,
        mayCreate: over.mayCreate ?? true,
        onNewTop: calls.onNewTop,
        onNewFolder: calls.onNewFolder,
        heading: over.heading,
      }}
    />,
    { files: over.files },
  );
  return { ...calls, container };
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
    tree({ mayCreate: false, role: "view", files: memoryFiles().port });
    expect(screen.queryByRole("button", { name: "make" })).toBeNull();
    expect(
      screen.queryByRole("button", { name: "section.newPage" }),
    ).toBeNull();
    expect(screen.queryByRole("button", { name: "newFolder" })).toBeNull();
  });

  it("offers over the loose pages what a folder's + offers", async () => {
    const calls = tree({ files: memoryFiles().port });
    const plus = async (name: string) => {
      const line = head("^pages$");
      await userEvent.click(
        line.querySelector<HTMLElement>('[aria-label="make"]')!,
      );
      await userEvent.click(screen.getByRole("menuitem", { name }));
    };

    await plus("section.newPage");
    expect(calls.onNewTop).toHaveBeenCalled();
    await plus("newFolder");
    expect(calls.onNewFolder).toHaveBeenCalledWith(null);
    await plus("section.upload");
    const chosen = new File(["a"], "a.txt");
    await userEvent.upload(
      calls.container.querySelector<HTMLInputElement>("input[type=file]")!,
      chosen,
    );
    expect(calls.onFiles).toHaveBeenCalledWith("", [chosen], false);
  });

  it("says a file under no page could not be sent", async () => {
    const { port } = memoryFiles();
    port.startUpload = () => Promise.reject(new Error("refused"));
    tree({ files: port });

    sendToFolder({ files: port, signedIn: undefined }, "", [
      new File(["a"], "lost.txt"),
    ]);

    expect(
      await screen.findByRole("button", { name: /file\.retry/ }),
    ).toBeInTheDocument();
    expect(screen.getByText("lost.txt")).toBeInTheDocument();
  });

  it("makes a folder from the foot", () => {
    const calls = tree();
    fireEvent.click(screen.getByRole("button", { name: "newFolder" }));
    expect(calls.onNewFolder).toHaveBeenCalledWith(null);
  });
});

describe("placing a part", () => {
  it("puts it before the one named, last where none is", () => {
    expect(placeSection(["a", "b", "c"], "c", "a")).toEqual(["c", "a", "b"]);
    expect(placeSection(["a", "b", "c"], "a", null)).toEqual(["b", "c", "a"]);
  });
});

describe("the tree under one title", () => {
  const under = (over: Parameters<typeof tree>[0] = {}) =>
    tree({ heading: "Mine", ...over });

  it("stands the folders as rows of it, in the person's order", () => {
    under({ menu: menu({ order: ["two"] }) });
    expect(rows()).toEqual(["", "two", "in", "one", "loose"]);
    expect(screen.getByRole("treeitem", { name: "Mine" })).toBeTruthy();
  });

  it("folds a folder as the person left it, and keeps the fold", () => {
    const calls = under({ menu: menu({ collapsed: ["two"] }) });
    expect(rows()).toEqual(["", "one", "two", "loose"]);
    fireEvent.keyDown(head("Two"), { key: "ArrowRight" });
    expect(calls.onMenu).toHaveBeenCalledWith({ collapsed: [] });
  });

  it("reorders a folder in the person's menu, moving no page", () => {
    const calls = under();
    fireEvent.keyDown(head("Two"), { key: "ArrowUp", altKey: true });
    expect(calls.onMenu).toHaveBeenCalledWith({ order: ["two", "one"] });
    expect(calls.onMove).not.toHaveBeenCalled();
  });

  it("puts a folder away from its menu, and brings it back", async () => {
    const calls = under({ role: "view" });
    fireEvent.contextMenu(head("Two"));
    await userEvent.click(
      screen.getByRole("menuitem", { name: "section.hide" }),
    );
    expect(calls.onMenu).toHaveBeenCalledWith({ hidden: ["two"] });
  });

  it("leaves a hidden folder out, with the way to it", () => {
    under({ menu: menu({ hidden: ["two"] }) });
    expect(rows()).toEqual(["", "one", "loose"]);
    expect(
      screen.getByRole("button", { name: "section.hidden count=1" }),
    ).toBeTruthy();
  });
});

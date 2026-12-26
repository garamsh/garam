import { act, fireEvent, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";

import {
  byId,
  expectTouchSized,
  makePage,
  mount,
} from "../../../testing/cowork";
import type { Role } from "../../port/model";
import { held, memoryFiles, refusal } from "../../../testing/files";
import { sendToFolder } from "../../files/folder-uploads";
import { LitAbove } from "../lit-above";
import { PageTree } from "../page-tree";
import { countUnder } from "../tree";

const pages = byId(
  makePage("a", { title: "Alpha", share: [{ who: "minji", role: "edit" }] }),
  makePage("b", { title: "Beta" }),
  makePage("a1", { parent: "a", title: "Child" }),
  makePage("blank", { title: "" }),
);

function tree(over: { current?: string | null; role?: Role | null } = {}) {
  const calls = { open: vi.fn(), newPage: vi.fn(), move: vi.fn() };
  mount(
    <PageTree
      pages={pages}
      current={over.current === undefined ? "a" : over.current}
      roleOn={() => (over.role === undefined ? "manage" : over.role)}
      rules={{ owner: "me", orgDefault: "view" }}
      onOpen={calls.open}
      onNewPage={calls.newPage}
      onMove={calls.move}
    />,
  );
  return calls;
}

const row = (title: string | RegExp) =>
  screen.getByRole("treeitem", { name: title });

describe("the tree of pages", () => {
  // The mockup's column: a top row starts 20px in, each level under it
  // 14px further. A shell adds no indent of its own.
  it("indents a row by its depth alone", () => {
    tree({ current: "a1" });

    expect(row(/Alpha/).style.paddingLeft).toBe("12px");
    expect(row(/Child/).style.paddingLeft).toBe("32px");
  });

  it("draws the icon the app gives a row's kind", () => {
    const Room = () => <svg data-testid="room" />;
    const File = () => <svg data-testid="page" />;
    mount(
      <PageTree
        pages={pages}
        current={null}
        roleOn={() => "view"}
        rules={{ owner: "me", orgDefault: "view" }}
        onOpen={() => {}}
        onNewPage={() => {}}
        onMove={() => {}}
        iconOf={(page) => (page.id === "b" ? Room : File)}
      />,
    );
    expect(within(row(/Beta/)).getByTestId("room")).toBeInTheDocument();
    expect(within(row(/Alpha/)).queryByTestId("room")).toBeNull();
  });

  it("lists the pages at the top, folds a page's own under it, and marks the one open", () => {
    tree({ current: "b" });
    expect(screen.getAllByRole("treeitem").map((r) => r.textContent)).toEqual([
      expect.stringContaining("Alpha"),
      expect.stringContaining("Beta"),
      expect.stringContaining("untitled"),
    ]);
    expect(row(/Alpha/)).toHaveAttribute("aria-expanded", "false");
    expect(row(/Beta/)).toHaveAttribute("aria-current", "page");
    expect(row(/Beta/)).not.toHaveAttribute("aria-expanded");
  });

  it("leaves unlit the open page a row above the tree is lit for", () => {
    mount(
      <LitAbove.Provider value="b">
        <PageTree
          pages={pages}
          current="b"
          roleOn={() => "view"}
          rules={{ owner: "me", orgDefault: "view" }}
          onOpen={() => {}}
          onNewPage={() => {}}
          onMove={() => {}}
        />
      </LitAbove.Provider>,
    );
    expect(row(/Beta/)).not.toHaveAttribute("aria-current");
    expect(row(/Beta/)).toHaveAttribute("aria-selected", "false");
    expect(row(/Beta/).className).not.toMatch(/(^| )bg-sidebar-accent( |$)/);
  });

  it("holds rows and their groups, with no list item between", () => {
    tree({ current: "a1" });
    expect(screen.getByRole("tree")).toContainElement(row(/Child/));
    expect(screen.queryAllByRole("listitem")).toEqual([]);
  });

  it("keeps the page open in sight by unfolding the pages above it", () => {
    tree({ current: "a1" });
    expect(row(/Alpha/)).toHaveAttribute("aria-expanded", "true");
    expect(row(/Child/)).toHaveAttribute("aria-level", "2");
  });

  it("is one Tab stop, on the page open or else the first row", () => {
    tree({ current: "b" });
    expect(row(/Beta/)).toHaveAttribute("tabindex", "0");
    expect(row(/Alpha/)).toHaveAttribute("tabindex", "-1");
  });

  it("opens a page when its row is pressed or Enter is pressed on it", async () => {
    const { open } = tree();
    await userEvent.click(row(/Beta/));
    expect(open).toHaveBeenLastCalledWith("b");
    row(/Alpha/).focus();
    await userEvent.keyboard("{Enter}");
    expect(open).toHaveBeenLastCalledWith("a");
  });

  it("moves along the rows with the arrows, Home and End", async () => {
    tree({ current: "a1" });
    row(/Alpha/).focus();
    await userEvent.keyboard("{ArrowDown}");
    expect(row(/Child/)).toHaveFocus();
    await userEvent.keyboard("{End}");
    expect(row(/untitled/)).toHaveFocus();
    await userEvent.keyboard("{ArrowUp}{Home}");
    expect(row(/Alpha/)).toHaveFocus();
  });

  it("folds a row out with Right and in with Left, and Left goes to the parent from a leaf", async () => {
    tree({ current: "b" });
    row(/Alpha/).focus();
    await userEvent.keyboard("{ArrowRight}");
    expect(row(/Alpha/)).toHaveAttribute("aria-expanded", "true");
    await userEvent.keyboard("{ArrowRight}");
    expect(row(/Child/)).toHaveFocus();
    await userEvent.keyboard("{ArrowLeft}");
    expect(row(/Alpha/)).toHaveFocus();
    await userEvent.keyboard("{ArrowLeft}");
    expect(row(/Alpha/)).toHaveAttribute("aria-expanded", "false");
  });

  it("makes a page inside one from the row's +", async () => {
    const { newPage } = tree({ current: "b" });
    await userEvent.click(
      screen.getAllByRole("button", { name: "block.subpage" })[0],
    );
    expect(newPage).toHaveBeenCalledWith("a");
    expect(row(/Alpha/)).toHaveAttribute("aria-expanded", "true");
  });

  it("marks a page that keeps access of its own", () => {
    tree();
    expect(screen.getAllByTitle("shareChanged")).toHaveLength(1);
  });

  it("holds a page inside and each page's four moves in its menu", async () => {
    tree({ current: "b" });
    await userEvent.click(
      screen.getAllByRole("button", { name: "pageMenu" })[1],
    );
    expect(screen.getAllByRole("menuitem").map((i) => i.textContent)).toEqual([
      "block.subpage",
      "moveUpAlt ↑",
      "moveDownAlt ↓",
      "moveInAlt →",
      "moveOutAlt ←",
    ]);
  });

  it("moves a page with Alt and an arrow, and says whether access changes", () => {
    const { move } = tree({ current: "b" });
    fireEvent.keyDown(row(/Beta/), { key: "ArrowUp", altKey: true });
    expect(move).toHaveBeenLastCalledWith({
      id: "b",
      parent: null,
      before: "a",
      changesAccess: false,
    });
    fireEvent.keyDown(row(/Beta/), { key: "ArrowRight", altKey: true });
    expect(move).toHaveBeenLastCalledWith({
      id: "b",
      parent: "a",
      before: null,
      changesAccess: true,
    });
  });

  it("moves a page from its menu", async () => {
    const { move } = tree({ current: "b" });
    await userEvent.click(
      screen.getAllByRole("button", { name: "pageMenu" })[1],
    );
    await userEvent.click(screen.getByRole("menuitem", { name: /moveUp/ }));
    expect(move).toHaveBeenCalledWith(
      expect.objectContaining({ id: "b", before: "a" }),
    );
  });

  it("makes no move where there is none to make", () => {
    const { move } = tree({ current: "a" });
    fireEvent.keyDown(row(/Alpha/), { key: "ArrowUp", altKey: true });
    expect(move).not.toHaveBeenCalled();
  });

  it("opens a row's menu from the keyboard with the menu key", () => {
    tree();
    fireEvent.keyDown(row(/Alpha/), { key: "ContextMenu" });
    expect(screen.getAllByRole("menuitem")).toHaveLength(5);
  });

  it("gives a reader no +, no menu and no move", () => {
    const { move } = tree({ role: "comment" });
    expect(screen.queryByRole("button", { name: "block.subpage" })).toBeNull();
    expect(screen.queryByRole("button", { name: "pageMenu" })).toBeNull();
    fireEvent.keyDown(row(/Alpha/), { key: "ArrowDown", altKey: true });
    fireEvent.keyDown(row(/Alpha/), { key: "ContextMenu" });
    expect(move).not.toHaveBeenCalled();
    expect(screen.queryByRole("menuitem")).toBeNull();
  });

  it("drops a page onto another's middle to put it inside, and onto its edge to put it beside", () => {
    const { move } = tree({ current: "b" });
    const drag = (from: string | RegExp, to: string | RegExp, y: number) => {
      const source = row(from);
      const target = row(to);
      target.getBoundingClientRect = () => new DOMRect(0, 0, 200, 100);
      fireEvent.dragStart(source, { dataTransfer: { effectAllowed: "" } });
      fireEvent(
        target,
        new MouseEvent("dragover", {
          bubbles: true,
          cancelable: true,
          clientY: y,
        }),
      );
      fireEvent.drop(target);
    };
    drag(/Beta/, /untitled/, 50);
    expect(move).toHaveBeenLastCalledWith(
      expect.objectContaining({ id: "b", parent: "blank", before: null }),
    );
    drag(/Beta/, /untitled/, 90);
    expect(move).toHaveBeenLastCalledWith(
      expect.objectContaining({ id: "b", parent: null, before: null }),
    );
    drag(/Beta/, /Alpha/, 10);
    expect(move).toHaveBeenLastCalledWith(
      expect.objectContaining({ id: "b", parent: null, before: "a" }),
    );
  });

  it("gives every press 44px with a finger", () => {
    const { container } =
      (tree({ current: "a1" }), { container: document.body });
    expectTouchSized(container);
  });
});

describe("folders in the tree", () => {
  const held = byId(
    makePage("p", { title: "Plain" }),
    makePage("d", { title: "", folder: true }),
    makePage("f", { title: "Photo" }),
    makePage("under", { parent: "p", title: "Under" }),
  );
  function folders(role: Role = "edit") {
    const calls = { folder: vi.fn(), move: vi.fn() };
    mount(
      <PageTree
        pages={held}
        current="under"
        roleOn={() => role}
        rules={{ owner: "me", orgDefault: "view" }}
        onOpen={() => {}}
        onNewPage={() => {}}
        onMove={calls.move}
        onFolder={calls.folder}
        mayBeFolder={(page) => page.id !== "f"}
      />,
    );
    return calls;
  }
  const menu = async (name: RegExp) => {
    fireEvent.keyDown(row(name), { key: "F10", shiftKey: true });
    return screen.findByRole("menu");
  };

  it("has no heading over the pages", () => {
    folders();
    expect(screen.queryByRole("heading")).toBeNull();
    expect(row(/untitledFolder/)).toBeInTheDocument();
  });

  it("turns a page into a folder and back from the keyboard", async () => {
    const calls = folders();
    let open = await menu(/Plain/);
    await userEvent.click(within(open).getByText("makeFolder"));
    expect(calls.folder).toHaveBeenLastCalledWith("p", true);
    open = await menu(/untitledFolder/);
    await userEvent.click(within(open).getByText("makePage"));
    expect(calls.folder).toHaveBeenLastCalledWith("d", false);
  });

  it("offers a page under another a folder", async () => {
    const calls = folders();
    const open = await menu(/Under/);
    await userEvent.click(within(open).getByText("makeFolder"));
    expect(calls.folder).toHaveBeenLastCalledWith("under", true);
  });

  it("offers a page that may not be one no folder", async () => {
    folders();
    const open = await menu(/Photo/);
    expect(within(open).queryByText("makeFolder")).toBeNull();
  });

  it("keeps a folder moved under a page a folder", () => {
    const calls = folders();
    fireEvent.keyDown(row(/untitledFolder/), {
      key: "ArrowRight",
      altKey: true,
    });
    expect(calls.move).toHaveBeenLastCalledWith(
      expect.objectContaining({ id: "d", parent: "p" }),
    );
  });
});

it("takes files on a folder's row alone", () => {
  const onFiles = vi.fn();
  mount(
    <PageTree
      pages={byId(
        makePage("p", { title: "Plain" }),
        makePage("d", { title: "Folder", folder: true }),
      )}
      current={null}
      roleOn={() => "edit"}
      rules={{ owner: "me", orgDefault: "view" }}
      onOpen={() => {}}
      onNewPage={() => {}}
      onMove={() => {}}
      onFiles={onFiles}
    />,
  );
  const file = new File(["a"], "a");
  const dataTransfer = { types: ["Files"], items: [], files: [file] };
  fireEvent.drop(screen.getByText("Plain"), { dataTransfer });
  expect(onFiles).not.toHaveBeenCalled();
  fireEvent.drop(screen.getByText("Folder"), { dataTransfer });
  expect(onFiles).toHaveBeenCalledWith("d", [file], false);
});

it("says on a closed folder's row that a file of it was not sent", async () => {
  const { port } = memoryFiles();
  const made = held();
  port.finishUpload = async () => {
    await made.promise;
    throw refusal("cowork.files_full");
  };
  mount(
    <PageTree
      pages={byId(makePage("d", { title: "Folder", folder: true }))}
      current={null}
      roleOn={() => "edit"}
      rules={{ owner: "me", orgDefault: "view" }}
      onOpen={() => {}}
      onNewPage={() => {}}
      onMove={() => {}}
    />,
    { files: port },
  );
  act(() => sendToFolder({ files: port }, "d", [new File(["abc"], "a")]));
  expect(screen.getByRole("img", { name: "tree.sending" })).toBeVisible();
  await act(async () => made.release());
  expect(
    await screen.findByRole("img", { name: "tree.notSent" }),
  ).toBeVisible();
});

describe("trashing from a row's menu", () => {
  const trashing = (role: Role) => {
    const trash = vi.fn();
    mount(
      <PageTree
        pages={pages}
        current="b"
        roleOn={() => role}
        rules={{ owner: "me", orgDefault: "view" }}
        onOpen={() => {}}
        onNewPage={() => {}}
        onMove={() => {}}
        onTrash={trash}
      />,
    );
    return trash;
  };

  it("offers the trash and hands over the row's page", async () => {
    const trash = trashing("edit");
    const user = userEvent.setup();
    await user.click(
      within(row(/Beta/)).getByRole("button", { name: /pageMenu/ }),
    );
    await user.click(screen.getByRole("menuitem", { name: /toTrash/ }));
    expect(trash).toHaveBeenCalledWith("b");
  });

  it("offers nothing to someone who only reads", () => {
    trashing("view");
    expect(
      within(row(/Beta/)).queryByRole("button", { name: /pageMenu/ }),
    ).toBeNull();
  });
});

describe("counting what goes with a page", () => {
  it("counts every page under it that is not in the trash", () => {
    const deep = byId(
      makePage("a"),
      makePage("b", { parent: "a" }),
      makePage("c", { parent: "b" }),
      makePage("d", { parent: "a", trashed: true }),
    );
    expect(countUnder(deep, "a")).toBe(2);
    expect(countUnder(deep, "c")).toBe(0);
  });
});

describe("the skills' page", () => {
  const draw = (
    held: ReturnType<typeof byId>,
    skills?: { current: boolean; onOpen: () => void },
    more: { onMove?: () => void; onFolder?: () => void } = {},
  ) =>
    mount(
      <PageTree
        pages={held}
        current={null}
        roleOn={() => "manage"}
        rules={{ owner: "me", orgDefault: "view" }}
        onOpen={() => {}}
        onNewPage={() => {}}
        onMove={more.onMove ?? (() => {})}
        onFolder={more.onFolder}
        onTrash={() => {}}
        skills={skills}
      />,
    );
  const kept = byId(
    makePage("k", { title: "kept", reserved: "skills" }),
    makePage("k1", { parent: "k", title: "Refunds" }),
  );

  it("has no row where the server knows no skills", () => {
    draw(pages);
    expect(screen.queryByRole("treeitem", { name: /skills/ })).toBeNull();
  });

  it("has its row before the page is there", async () => {
    const onOpen = vi.fn();
    draw(pages, { current: false, onOpen });
    await userEvent.click(row(/skills/));
    expect(onOpen).toHaveBeenCalled();
  });

  it("is one row, under the screen's word, once the page is there", () => {
    draw(kept, { current: false, onOpen: () => {} });
    expect(screen.getAllByRole("treeitem", { name: /skills/ })).toHaveLength(1);
    expect(screen.queryByText("kept")).toBeNull();
  });

  it("is not moved by Alt and an arrow", async () => {
    const onMove = vi.fn();
    draw(byId(makePage("a"), ...Object.values(kept)), undefined, { onMove });
    row(/skills/).focus();
    await userEvent.keyboard("{Alt>}{ArrowUp}{ArrowDown}{ArrowRight}{/Alt}");
    expect(onMove).not.toHaveBeenCalled();
  });

  it("is made no folder", async () => {
    draw(
      byId(
        makePage("a", { title: "plain" }),
        makePage("k", { reserved: "skills" }),
      ),
      undefined,
      { onFolder: () => {} },
    );
    const menuOf = (name: RegExp) =>
      userEvent.click(
        within(row(name)).getByRole("button", { name: /pageMenu/ }),
      );
    await menuOf(/plain/);
    expect(screen.getByRole("menuitem", { name: /makeFolder/ })).toBeVisible();
    await userEvent.keyboard("{Escape}");
    await menuOf(/skills/);
    expect(screen.queryByRole("menuitem", { name: /makeFolder/ })).toBeNull();
  });

  it("is left upwards for the row above", async () => {
    draw(byId(makePage("a", { title: "above" })), {
      current: false,
      onOpen: () => {},
    });
    row(/skills/).focus();
    await userEvent.keyboard("{ArrowUp}");
    expect(row(/above/)).toHaveFocus();
  });

  it("is neither dragged, moved nor trashed", async () => {
    draw(kept);
    const top = row(/skills/);
    expect(top).not.toHaveAttribute("draggable", "true");
    const more = within(top).queryByRole("button", { name: /pageMenu/ });
    if (more) await userEvent.click(more);
    expect(screen.queryByRole("menuitem", { name: /toTrash/ })).toBeNull();
    expect(screen.queryByRole("menuitem", { name: /move/i })).toBeNull();
  });
});

describe("a row's copy", () => {
  const draw = (role: "edit" | "view", mayDuplicate?: () => boolean) => {
    const onDuplicate = vi.fn();
    mount(
      <PageTree
        pages={byId(makePage("a", { title: "plain" }))}
        current={null}
        roleOn={() => role}
        rules={{ owner: "me", orgDefault: "view" }}
        onOpen={() => {}}
        onNewPage={() => {}}
        onMove={() => {}}
        onTrash={() => {}}
        onDuplicate={onDuplicate}
        mayDuplicate={mayDuplicate}
      />,
    );
    return onDuplicate;
  };
  const menu = async () => {
    const more = within(row(/plain/)).queryByRole("button", {
      name: /pageMenu/,
    });
    if (more) await userEvent.click(more);
    return screen.queryByRole("menuitem", { name: /duplicate/ });
  };

  it("is made from the row's menu by one who may write the page", async () => {
    const onDuplicate = draw("edit");
    await userEvent.click((await menu())!);
    expect(onDuplicate).toHaveBeenCalledWith("a");
  });

  it("is not offered to a reader", async () => {
    draw("view");
    expect(await menu()).toBeNull();
  });

  it("is not offered of a page the app does not copy", async () => {
    draw("edit", () => false);
    expect(await menu()).toBeNull();
  });
});

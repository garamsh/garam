import {
  act,
  createEvent,
  fireEvent,
  screen,
  waitFor,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { createRef } from "react";
import { describe, expect, it, vi } from "vitest";

import { expectTouchSized, makePage, mount } from "../../../testing/cowork";
import { held, memoryFiles, refusal } from "../../../testing/files";
import type { CollectionActions } from "../../collection/actions";
import { Collection } from "../../collection/collection";
import { listed } from "../../collection/listed";
import { PageView, type PageActions } from "../../page/page-view";
import { droppedFiles, reorder, sendToDrawer } from "../drawer-uploads";
import type { FilePort } from "../port";
import { uploadsOf } from "../upload";

const drawer = (over = {}) =>
  makePage("d", { drawer: true, collection: true, view: "list", ...over });
const inside = (id: string, over = {}) =>
  makePage(id, { parent: "d", title: id, ...over });
const chosen = (...names: string[]) =>
  names.map((name) => new File(["abc"], name));

const actions = (over: Partial<CollectionActions> = {}) =>
  ({
    go: vi.fn(),
    create: vi.fn(),
    movePage: vi.fn(),
    setTitle: vi.fn(),
    kept: vi.fn(),
    ...over,
  }) as unknown as CollectionActions;

const list = (
  port: FilePort,
  a = actions(),
  over: Partial<Parameters<typeof Collection>[0]> = {},
) =>
  mount(
    <Collection
      page={drawer()}
      items={[]}
      counts={{}}
      readOnly={false}
      actions={a}
      {...over}
    />,
    { files: port },
  );

describe("files sent into a drawer", () => {
  it("sends three at once, lets one fail alone and mends the order", async () => {
    const { port } = memoryFiles();
    const gates = new Map<string, ReturnType<typeof held>>();
    const started: string[] = [];
    const finish = port.finishUpload;
    port.finishUpload = async (id) => {
      const name = (await port.getUpload(id)).id;
      started.push(name);
      const gate = held();
      gates.set(name, gate);
      await gate.promise;
      return finish(id);
    };
    const a = actions();
    list(port, a);
    act(() => sendToDrawer({ files: port }, "d", chosen("1", "2", "3", "4")));
    await waitFor(() => expect(started).toEqual(["u1", "u2", "u3"]));
    await act(async () => gates.get("u2")!.release());
    await waitFor(() => expect(started).toHaveLength(4));
    await act(async () => gates.get("u1")!.fail(refusal("cowork.files_full")));
    await act(async () => gates.get("u4")!.release());
    expect(a.movePage).not.toHaveBeenCalled();
    await act(async () => gates.get("u3")!.release());
    // Made 2, 4, 3: the third was chosen before the fourth.
    await waitFor(() =>
      expect(a.movePage).toHaveBeenCalledWith("page-u3", "page-u4"),
    );
    expect(a.movePage).toHaveBeenCalledTimes(1);
    expect(a.kept).toHaveBeenCalled();
    // The one that failed stays, to be tried again.
    expect(uploadsOf(port).list()).toHaveLength(1);
    expect(screen.getByRole("button", { name: "file.retry" })).toBeVisible();
  });

  it("says where to move for any order of finishing", () => {
    const after = (kept: number[]) => {
      const sent = kept.map((k, i) => ({ page: `p${i}`, kept: k }));
      const order = [...sent]
        .sort((a, b) => a.kept - b.kept)
        .map((s) => s.page);
      for (const move of reorder(sent)) {
        order.splice(order.indexOf(move.page), 1);
        order.splice(order.indexOf(move.before), 0, move.page);
      }
      return order;
    };
    const want = ["p0", "p1", "p2", "p3"];
    for (const kept of [
      [1, 2, 3, 4],
      [4, 3, 2, 1],
      [2, 4, 1, 3],
      [3, 1, 4, 2],
    ])
      expect(after(kept)).toEqual(want);
  });

  it("takes no folder", () => {
    const file = new File(["a"], "a");
    const item = (folder: boolean) => ({
      kind: "file",
      webkitGetAsEntry: () => ({ isDirectory: folder }),
      getAsFile: () => file,
    });
    expect(
      droppedFiles({
        items: [item(true), item(false)],
        files: [],
      } as unknown as DataTransfer),
    ).toEqual({ files: [file], folder: true });
  });
});

describe("a drawer's list", () => {
  it("says it is empty and offers both ways of adding, to a writer alone", async () => {
    const { port } = memoryFiles();
    const a = actions();
    const { container, unmount } = list(port, a);
    expect(screen.getByText("drawer.empty")).toBeVisible();
    expect(screen.getAllByRole("button", { name: "newPage" })).toHaveLength(1);
    expectTouchSized(container);
    const input =
      container.querySelector<HTMLInputElement>("input[type=file]")!;
    await userEvent.upload(input, chosen("x"));
    await waitFor(() => expect(a.kept).toHaveBeenCalled());
    unmount();
    list(port, actions(), { readOnly: true });
    expect(
      screen.queryByRole("button", { name: "drawer.addFiles" }),
    ).toBeNull();
  });

  it("offers a row's move, download and trash, and a reader the download", async () => {
    const { port } = memoryFiles();
    port.download = vi.fn(async () => {});
    const a = actions({ move: vi.fn(), trash: vi.fn() });
    const items = [inside("f", { file: { type: "image/png", size: 2048 } })];
    const { unmount } = list(port, a, { items });
    expect(screen.getByText("2 KB")).toBeVisible();
    await userEvent.click(
      screen.getByRole("button", { name: "row.more name=f" }),
    );
    expect(screen.getAllByRole("menuitem").map((i) => i.textContent)).toEqual([
      "row.move",
      "file.download name=f",
      "toTrash",
    ]);
    await userEvent.click(screen.getByRole("menuitem", { name: "row.move" }));
    expect(a.move).toHaveBeenCalledWith("f");
    unmount();
    list(port, a, { items, readOnly: true });
    await userEvent.click(
      screen.getByRole("button", { name: "row.more name=f" }),
    );
    expect(screen.getAllByRole("menuitem")).toHaveLength(1);
    await userEvent.click(screen.getByRole("menuitem"));
    expect(port.download).toHaveBeenCalledWith("f");
  });

  it("picks an order, turns it about, and drags no row under it", async () => {
    const { port } = memoryFiles();
    const a = actions({ sortBy: vi.fn(), showMore: vi.fn() });
    const { container } = list(port, a, {
      items: [inside("a")],
      sort: { by: "title" },
    });
    expect(container.querySelector("[draggable]")).toBeNull();
    await userEvent.click(
      screen.getByRole("button", { name: "drawer.sort.title" }),
    );
    await userEvent.click(
      screen.getByRole("menuitem", { name: "drawer.sort.title" }),
    );
    expect(a.sortBy).toHaveBeenCalledWith({ by: "title", desc: true });
    await userEvent.click(
      screen.getByRole("button", { name: "drawer.showMore" }),
    );
    expect(a.showMore).toHaveBeenCalled();
  });

  it("lists on another page the files no line names", () => {
    const file = { type: "image/png", size: 1 };
    const kids = [inside("a", { file }), inside("b", { file }), inside("c")];
    const blocks = [{ id: "l", type: "page", ref: "a", text: "", by: "me" }];
    expect(listed(kids, blocks as never).map((k) => k.id)).toEqual(["b", "c"]);
  });
});

describe("a drawer's page", () => {
  const view = (
    port: FilePort,
    role: "edit" | "view" = "edit",
    page = drawer({ title: "" }),
  ) =>
    mount(
      <PageView
        page={page}
        pages={{ d: page }}
        sheet={[]}
        role={role}
        owner="me"
        save="saved"
        here={[]}
        chats={0}
        chatOpen={false}
        preview={null}
        closePreview={() => {}}
        titleRef={createRef<HTMLDivElement>()}
        actions={{} as PageActions}
        body={() => <p data-testid="words">words</p>}
        inside={() => <p>inside</p>}
      />,
      { files: port },
    );
  const drop = (files: File[]) => {
    const at = screen.getByText("inside");
    const event = createEvent.drop(at);
    Object.defineProperty(event, "dataTransfer", {
      value: { types: ["Files"], items: [], files },
    });
    fireEvent(at, event);
    return event;
  };

  it("offers to write in place of its words, and shows a reader none", async () => {
    const { port } = memoryFiles();
    const { unmount } = view(port);
    expect(screen.getByRole("textbox", { name: "title" })).toHaveAttribute(
      "data-placeholder",
      "untitledDrawer",
    );
    expect(screen.queryByTestId("words")).toBeNull();
    await userEvent.click(
      screen.getByRole("button", { name: "drawer.writeAbout" }),
    );
    expect(screen.getByTestId("words")).toBeVisible();
    unmount();
    view(port, "view");
    expect(screen.queryByTestId("words")).toBeNull();
    expect(
      screen.queryByRole("button", { name: "drawer.writeAbout" }),
    ).toBeNull();
    expect(screen.getByText("inside")).toBeVisible();
  });

  it("takes files let go anywhere on it", async () => {
    const { port } = memoryFiles();
    view(port);
    let event!: Event;
    await act(async () => {
      event = drop(chosen("a.txt"));
    });
    expect(event.defaultPrevented).toBe(true);
    expect(uploadsOf(port).list()).toMatchObject([
      { name: "a.txt", host: "d", drawer: true },
    ]);
  });

  it("takes none from a reader", async () => {
    const { port } = memoryFiles();
    view(port, "view");
    await act(async () => void drop(chosen("a.txt")));
    expect(uploadsOf(port).list()).toEqual([]);
  });
});

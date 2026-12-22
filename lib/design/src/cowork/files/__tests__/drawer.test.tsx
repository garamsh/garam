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
import { droppedFiles, sendToDrawer } from "../drawer-uploads";
import type { FilePort } from "../port";
import { reorder, uploadsOf } from "../upload";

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
  // A port whose files are made only as each is let go.
  const gated = () => {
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
    const let_ = (id: string) => act(async () => gates.get(id)!.release());
    const fail = (id: string) =>
      act(async () => gates.get(id)!.fail(refusal("cowork.files_full")));
    return { port, started, release: let_, fail };
  };

  it("sends three at once, lets one fail alone and mends the order", async () => {
    const { port, started, release, fail } = gated();
    port.movePage = vi.fn(async () => {});
    const a = actions();
    list(port, a);
    act(() => sendToDrawer({ files: port }, "d", chosen("1", "2", "3", "4")));
    await waitFor(() => expect(started).toEqual(["u1", "u2", "u3"]));
    await release("u2");
    await waitFor(() => expect(started).toHaveLength(4));
    await fail("u1");
    await release("u4");
    expect(port.movePage).not.toHaveBeenCalled();
    await release("u3");
    // Made 2, 4, 3: the third was chosen before the fourth.
    await waitFor(() =>
      expect(port.movePage).toHaveBeenCalledWith("page-u4", "d", "page-u3"),
    );
    expect(port.movePage).toHaveBeenCalledTimes(1);
    expect(a.kept).toHaveBeenCalled();
    // The one that failed stays, to be tried again.
    await waitFor(() => expect(uploadsOf(port).list()).toHaveLength(1));
    expect(screen.getByRole("button", { name: "file.retry" })).toBeVisible();
    // Tried again, it takes the place it was chosen for: before the rest.
    vi.mocked(port.movePage).mockClear();
    await userEvent.click(screen.getByRole("button", { name: "file.retry" }));
    await waitFor(() => expect(started).toHaveLength(5));
    await release("u1");
    await waitFor(() => expect(uploadsOf(port).list()).toEqual([]));
    expect(vi.mocked(port.movePage).mock.calls).toEqual([
      ["page-u2", "d", "page-u1"],
      ["page-u3", "d", "page-u2"],
      ["page-u4", "d", "page-u3"],
    ]);
  });

  it("moves one page at a time, with the drawer closed", async () => {
    const { port, started, release } = gated();
    const asked: string[] = [];
    const over = held();
    port.movePage = async (page) => {
      asked.push(page);
      if (asked.length === 1) await over.promise;
    };
    act(() => sendToDrawer({ files: port }, "d", chosen("a", "b", "c")));
    await waitFor(() => expect(started).toHaveLength(3));
    for (const id of ["u3", "u2", "u1"]) await release(id);
    await waitFor(() => expect(asked).toEqual(["page-u2"]));
    await act(async () => over.release());
    await waitFor(() => expect(asked).toEqual(["page-u2", "page-u3"]));
    await waitFor(() => expect(uploadsOf(port).list()).toEqual([]));
  });

  it("says where to move for any order of finishing", () => {
    const want = ["a", "b", "c", "d"];
    for (const made of [
      want,
      ["d", "c", "b", "a"],
      ["b", "d", "a", "c"],
      ["c", "a", "d", "b"],
    ]) {
      const stand = [...made];
      const order = [...made];
      for (const move of reorder(want, stand)) {
        order.splice(order.indexOf(move.page), 1);
        order.splice(order.indexOf(move.after) + 1, 0, move.page);
      }
      expect(order).toEqual(want);
      expect(stand).toEqual(want);
    }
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
    vi.mocked(port.download).mockRejectedValueOnce(new Error("no"));
    await userEvent.click(
      screen.getByRole("button", { name: "row.more name=f" }),
    );
    await userEvent.click(screen.getByRole("menuitem"));
    expect(screen.getByRole("alert")).toHaveTextContent("file.notDownloaded");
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
      screen.getByRole("button", {
        name: /^drawer\.sort\.title ?drawer\.way\.asc$/,
      }),
    );
    await userEvent.click(
      screen.getByRole("menuitem", {
        name: /^drawer\.sort\.title ?drawer\.way\.asc$/,
      }),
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
    port.finishUpload = () => new Promise(() => {});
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

  it("takes none from a reader, and keeps the browser from opening it", async () => {
    const { port } = memoryFiles();
    view(port, "view");
    const at = screen.getByText("inside");
    const over = createEvent.dragOver(at);
    const dataTransfer = { types: ["Files"], dropEffect: "" };
    Object.defineProperty(over, "dataTransfer", { value: dataTransfer });
    fireEvent(at, over);
    expect(over.defaultPrevented).toBe(true);
    expect(dataTransfer.dropEffect).toBe("none");
    let event!: Event;
    await act(async () => {
      event = drop(chosen("a.txt"));
    });
    expect(event.defaultPrevented).toBe(true);
    expect(uploadsOf(port).list()).toEqual([]);
  });
});

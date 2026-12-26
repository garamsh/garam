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
import { droppedFiles, sendToFolder } from "../folder-uploads";
import type { FilePort } from "../port";
import { nextMove, uploadsOf } from "../upload";

const folder = (over = {}) =>
  makePage("d", { folder: true, collection: true, view: "list", ...over });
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
      page={folder()}
      items={[]}
      counts={{}}
      readOnly={false}
      actions={a}
      {...over}
    />,
    { files: port },
  );

describe("files sent into a folder", () => {
  // A port whose files are sent only as each is let go.
  const gated = () => {
    const files = memoryFiles();
    const { port } = files;
    const gates = new Map<string, ReturnType<typeof held>>();
    const started: string[] = [];
    const put = port.putPart;
    port.putPart = async (id, part, bytes, signal) => {
      started.push(id);
      const gate = held();
      gates.set(id, gate);
      await gate.promise;
      return put(id, part, bytes, signal);
    };
    const release = (id: string) => act(async () => gates.get(id)!.release());
    const fail = (id: string) =>
      act(async () => gates.get(id)!.fail(refusal("cowork.files_full")));
    return { port, row: files.row, started, release, fail };
  };
  const send = (port: FilePort, ...names: string[]) =>
    act(() => sendToFolder({ files: port }, "d", chosen(...names)));
  const over = (port: FilePort, left = 0) =>
    waitFor(() => expect(uploadsOf(port).list()).toHaveLength(left));

  it("sends three at once, lets one fail alone and mends the order", async () => {
    const { port, row, started, release, fail } = gated();
    const move = vi.spyOn(port, "movePage");
    row("d").push("old");
    const a = actions();
    list(port, a);
    send(port, "1", "2", "3", "4");
    await waitFor(() => expect(started).toEqual(["u1", "u2", "u3"]));
    await release("u2");
    await waitFor(() => expect(started).toHaveLength(4));
    await fail("u1");
    await release("u4");
    expect(move).not.toHaveBeenCalled();
    await release("u3");
    // Made 2, 4, 3: the third was chosen before the fourth.
    await over(port, 1);
    expect(move.mock.calls).toEqual([["page-u4", "d", "page-u3"]]);
    expect(a.kept).toHaveBeenCalled();
    // Tried again, it alone is moved, ahead of the rest.
    move.mockClear();
    await userEvent.click(screen.getByRole("button", { name: "file.retry" }));
    await waitFor(() => expect(started).toHaveLength(5));
    await release("u1");
    await over(port);
    expect(move.mock.calls).toEqual([["page-u1", "d", "old"]]);
    expect(row("d")).toEqual([
      "old",
      "page-u1",
      "page-u2",
      "page-u3",
      "page-u4",
    ]);
  });

  it("leaves alone what a person moved and what left the folder", async () => {
    const { port, row, started, release } = gated();
    row("d").push("old");
    send(port, "a", "b", "c", "e");
    await waitFor(() => expect(started).toHaveLength(3));
    await release("u3");
    await waitFor(() => expect(started).toHaveLength(4));
    await release("u4");
    await release("u2");
    // Made c, e, b. The person puts e first and takes c away.
    await port.movePage("page-u4", "d", "");
    row("d").splice(row("d").indexOf("page-u3"), 1);
    const move = vi.spyOn(port, "movePage");
    await release("u1");
    await over(port);
    expect(move.mock.calls).toEqual([["page-u2", "d", "page-u1"]]);
    expect(row("d")).toEqual(["page-u4", "old", "page-u1", "page-u2"]);
  });

  it("reads the folder again before each move", async () => {
    const { port, row, started, release } = gated();
    const asked: string[] = [];
    const first = held();
    const real = port.movePage;
    port.movePage = async (page, parent, after) => {
      asked.push(page);
      await real(page, parent, after);
      if (asked.length === 1) await first.promise;
    };
    send(port, "a", "b", "c");
    await waitFor(() => expect(started).toHaveLength(3));
    for (const id of ["u3", "u2", "u1"]) await release(id);
    await waitFor(() => expect(asked).toEqual(["page-u2"]));
    // While the first move runs, the person puts the third file between
    // the other two.
    await real("page-u3", "d", "page-u1");
    await act(async () => first.release());
    await over(port);
    expect(asked).toEqual(["page-u2"]);
    expect(row("d")).toEqual(["page-u1", "page-u3", "page-u2"]);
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
      const now = [...made];
      const placed = new Set<string>();
      for (;;) {
        const move = nextMove(want, [], stand, now, placed);
        if (!move) break;
        now.splice(now.indexOf(move.page), 1);
        now.splice(now.indexOf(move.after) + 1, 0, move.page);
      }
      expect(now).toEqual(want);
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
    ).toEqual({ files: [file], directory: true });
  });
});

describe("a folder's list", () => {
  it("says it is empty and offers both ways of adding, to a writer alone", async () => {
    const { port } = memoryFiles();
    const a = actions();
    const { container, unmount } = list(port, a);
    expect(screen.getByText("folder.empty")).toBeVisible();
    expect(screen.getAllByRole("button", { name: "newPage" })).toHaveLength(1);
    expectTouchSized(container);
    const input =
      container.querySelector<HTMLInputElement>("input[type=file]")!;
    await userEvent.upload(input, chosen("x"));
    await waitFor(() => expect(a.kept).toHaveBeenCalled());
    unmount();
    list(port, actions(), { readOnly: true });
    expect(screen.queryByRole("button", { name: "folder.upload" })).toBeNull();
  });

  it("offers a row's move, download and trash, and a reader the download", async () => {
    const { port } = memoryFiles();
    port.download = vi.fn(async () => {});
    const a = actions({
      move: vi.fn(),
      trash: vi.fn(),
      layouts: { read: () => "list", write: () => {} },
    });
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
        name: /^folder\.sort\.title ?folder\.way\.asc$/,
      }),
    );
    await userEvent.click(
      screen.getByRole("menuitem", {
        name: /^folder\.sort\.title ?folder\.way\.asc$/,
      }),
    );
    expect(a.sortBy).toHaveBeenCalledWith({ by: "title", desc: true });
    await userEvent.click(
      screen.getByRole("button", { name: "folder.showMore" }),
    );
    expect(a.showMore).toHaveBeenCalled();
  });

  it("counts a board's column as the least it holds while more is unread", () => {
    const { port } = memoryFiles();
    const board = folder({
      view: "board",
      sheet: [{ id: "s", name: "Status", kind: "status" }],
      groupBy: "s",
    });
    const over = {
      page: board,
      items: [inside("a", { values: { s: "done" } })],
    };
    const { unmount } = list(port, actions(), over);
    expect(screen.getByText("1")).toBeInTheDocument();
    unmount();
    list(port, actions({ showMore: vi.fn() }), over);
    expect(screen.getByText("1+")).toBeInTheDocument();
  });

  it("lists on another page the files no line names", () => {
    const file = { type: "image/png", size: 1 };
    const kids = [inside("a", { file }), inside("b", { file }), inside("c")];
    const blocks = [{ id: "l", type: "page", ref: "a", text: "", by: "me" }];
    expect(listed(kids, blocks as never).map((k) => k.id)).toEqual(["b", "c"]);
  });
});

describe("a folder's page", () => {
  const view = (
    port: FilePort,
    role: "edit" | "view" = "edit",
    page = folder({ title: "" }),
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
      "untitledFolder",
    );
    expect(screen.queryByTestId("words")).toBeNull();
    await userEvent.click(
      screen.getByRole("button", { name: "folder.writeAbout" }),
    );
    expect(screen.getByTestId("words")).toBeVisible();
    unmount();
    view(port, "view");
    expect(screen.queryByTestId("words")).toBeNull();
    expect(
      screen.queryByRole("button", { name: "folder.writeAbout" }),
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
      { name: "a.txt", host: "d", folder: true },
    ]);
  });

  it("takes none where no file can be kept", async () => {
    const { port } = memoryFiles();
    vi.spyOn(port, "room").mockResolvedValue({
      usable: false,
      fileLimit: 0,
      left: 0,
      returning: 0,
    });
    view(port);
    await act(async () => {});
    let event!: Event;
    await act(async () => {
      event = drop(chosen("a.txt"));
    });
    expect(event.defaultPrevented).toBe(true);
    expect(uploadsOf(port).list()).toEqual([]);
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

describe("an upload the server refuses", () => {
  it.each([
    ["cowork.uploads", "file.tooMany"],
    ["cowork.uploads_room", "file.reserved"],
  ])("says why, for %s", async (code, word) => {
    const { port } = memoryFiles();
    port.startUpload = async () => {
      throw refusal(code, { status: 429 });
    };
    list(port);
    await act(() => sendToFolder({ files: port }, "d", chosen("a")));
    expect(await screen.findByText(word)).toBeVisible();
  });
});

describe("a folder where no file can be kept", () => {
  it("draws no button to send one", async () => {
    const { port } = memoryFiles();
    const room = vi.spyOn(port, "room").mockResolvedValue({
      usable: false,
      fileLimit: 0,
      left: 0,
      returning: 0,
    });
    list(port);
    await waitFor(() => expect(room).toHaveBeenCalled());
    await waitFor(() =>
      expect(screen.queryByRole("button", { name: /file\.upload/ })).toBeNull(),
    );
  });
});

describe("closing the window", () => {
  it("is asked about while a file is on its way, and not after", async () => {
    // Other tests leave uploads of their own on the way, so only what
    // these uploads listen with is looked at.
    const add = vi.spyOn(globalThis, "addEventListener");
    const remove = vi.spyOn(globalThis, "removeEventListener");
    const { port } = memoryFiles();
    const gate = held();
    const put = port.putPart;
    port.putPart = async (id, n, blob, signal) => {
      await gate.promise;
      await put(id, n, blob, signal);
    };
    await act(() => sendToFolder({ files: port }, "d", chosen("a")));
    const ask = add.mock.calls.find(([type]) => type === "beforeunload")![1];
    const event = new Event("beforeunload", { cancelable: true });
    (ask as EventListener)(event);
    expect(event.defaultPrevented).toBe(true);
    remove.mockClear();
    await act(async () => gate.release());
    await waitFor(() => expect(uploadsOf(port).list()).toEqual([]));
    expect(remove).toHaveBeenLastCalledWith("beforeunload", ask);
    vi.restoreAllMocks();
  });
});

import { act, renderHook, waitFor } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

import { makePage } from "../../../testing/cowork";
import type { Page } from "../../port/model";
import type { CoworkPort, DraftStore, KeptWriting } from "../../port/port";
import { draftOf } from "../draft";
import {
  discard,
  dropAll,
  stranded,
  noteAll,
  usePage,
  useUnsaved,
} from "../use-page";

const line = (id: string, text: string) => ({
  id,
  type: "p" as const,
  text,
  by: "me",
});

const first = makePage("p", {
  title: "First",
  version: 3,
  blocks: [line("a", "untouched"), line("b", "second")],
});

// A store in memory, as a computer's would answer.
function memory() {
  const records = new Map<string, KeptWriting>();
  const store = {
    records,
    keep: vi.fn<DraftStore["keep"]>(async (w) => {
      records.set(w.id, structuredClone(w));
      return "kept";
    }),
    drop: vi.fn(async (id: string) => void records.delete(id)),
    take: vi.fn(async (page: string) =>
      structuredClone([...records.values()].filter((w) => w.page === page)),
    ),
    pages: vi.fn(async () =>
      [...records.values()].map((w) => ({ page: w.page, at: 0 })),
    ),
    discard: vi.fn(async (page: string) => {
      for (const w of records.values())
        if (w.page === page) records.delete(w.id);
    }),
    access: vi.fn<DraftStore["access"]>(async () => {}),
  };
  return store;
}

type Store = ReturnType<typeof memory>;

// A server, and one window's port onto it.
function server(store: Store, page: Page = first) {
  const held: (() => void)[] = [];
  let holding = false;
  let now = structuredClone(page);
  let role = "edit";
  let refusal: number | null = null;
  let unwritable = false;
  let lost: ((error: Error) => void) | undefined;
  const refuse = () => {
    if (refusal !== null)
      throw Object.assign(new Error("refused"), { status: refusal });
  };
  const changePage = vi.fn(
    async (_: string, change: Partial<Page>, over: number) => {
      refuse();
      if (unwritable) throw new Error("unwritable");
      if (over !== now.version)
        throw Object.assign(new Error("stale"), { status: 409 });
      if (holding) await new Promise<void>((done) => held.push(done));
      now = { ...now, ...change, version: now.version + 1 };
      return structuredClone(now);
    },
  );
  const window = () =>
    ({
      drafts: store,
      getPage: async () => {
        refuse();
        return structuredClone(now);
      },
      roleOn: async () => role,
      listShares: async () => [],
      openLive: (_: string, __: unknown, onLost: (error: Error) => void) => {
        lost = onLost;
        return { close: () => {} };
      },
      changePage,
    }) as unknown as CoworkPort;
  return {
    window,
    changePage,
    page: () => now,
    lines: () => now.blocks.map((b) => b.text),
    set: (change: Partial<Page>) => {
      now = { ...now, ...change, version: now.version + 1 };
    },
    role: (next: string) => {
      role = next;
    },
    refuse: (status: number | null) => {
      refusal = status;
    },
    // Writes fail while reads go on.
    unwritable: () => {
      unwritable = true;
    },
    lose: () => lost!(new Error("lost")),
    hold: () => {
      holding = true;
    },
    release: () => {
      holding = false;
      held.splice(0).forEach((done) => done());
    },
  };
}

const open = async (port: CoworkPort) => {
  const hook = renderHook(() => usePage(port, "p"));
  await waitFor(() => expect(hook.result.current.page).not.toBeNull());
  return hook;
};

const texts = (w: KeptWriting) => w.draft.runs.flatMap((r) => r.lines);
const only = (store: Store) => [...store.records.values()];

// A record of `mine` written over `read`, as an earlier window left it.
async function left(
  store: Store,
  id: string,
  mine: Partial<Page>,
  read: Page = first,
) {
  const draft = await draftOf(read, { ...read, ...mine }, null, () => "");
  store.records.set(id, {
    id,
    page: read.id,
    version: read.version,
    draft: draft!,
  });
}

const added = (...more: string[]) => [
  ...first.blocks,
  ...more.map((text, i) => line(`n${i}`, text)),
];

describe("the record of unsaved writing", () => {
  it("holds no unchanged line, and goes once the write is taken", async () => {
    const store = memory();
    const at = server(store);
    const { result } = await open(at.window());
    at.hold();
    act(() => result.current.setBlocks(added("typed")));
    act(() => void result.current.saved());
    // As the write goes out, not only when the next record is due.
    await waitFor(() => expect(store.records.size).toBe(1), { timeout: 200 });
    expect(texts(only(store)[0])).toEqual(["typed"]);
    expect(JSON.stringify(only(store))).not.toContain("untouched");
    expect(result.current.kept).toBe("kept");
    await act(async () => at.release());
    await waitFor(() => expect(store.records.size).toBe(0));
    expect(result.current.kept).toBeNull();
  });

  it("is written while nothing can be sent", async () => {
    const store = memory();
    const at = server(store);
    const { result } = await open(at.window());
    at.refuse(503);
    act(() => result.current.setBlocks(added("one")));
    await waitFor(() => expect(result.current.save).toBe("failed"));
    act(() => result.current.setBlocks(added("one", "two")));
    await waitFor(() => expect(texts(only(store)[0])).toEqual(["one", "two"]), {
      timeout: 1000,
    });
  });

  it("is written at once as the tab is hidden", async () => {
    const store = memory();
    const at = server(store);
    const { result } = await open(at.window());
    at.refuse(503);
    act(() => result.current.setBlocks(added("one")));
    await waitFor(() => expect(result.current.save).toBe("failed"));
    act(() => result.current.setBlocks(added("one", "two")));
    vi.spyOn(document, "visibilityState", "get").mockReturnValue("hidden");
    act(() => {
      document.dispatchEvent(new Event("visibilitychange"));
    });
    await waitFor(() => expect(texts(only(store)[0])).toEqual(["one", "two"]), {
      timeout: 200,
    });
    vi.restoreAllMocks();
  });

  it("holds the person's side while a conflict is open", async () => {
    const store = memory();
    const at = server(store);
    const { result } = await open(at.window());
    at.set({ blocks: [first.blocks[0], line("b", "theirs")] });
    at.refuse(503);
    act(() => result.current.setBlocks([first.blocks[0], line("b", "mine")]));
    await waitFor(() => expect(result.current.save).toBe("failed"));
    at.refuse(null);
    await act(() => result.current.retry());
    expect(result.current.save).toBe("conflict");
    await waitFor(() => expect(texts(only(store)[0])).toEqual(["mine"]));
    expect(only(store)[0].version).toBe(first.version);
    act(() => result.current.resolve("theirs"));
    await waitFor(() => expect(store.records.size).toBe(0));
  });

  it("drops from it what the server took before the conflict", async () => {
    const store = memory();
    const at = server(store);
    const { result } = await open(at.window());
    at.hold();
    act(() => result.current.setTitle("Renamed"));
    act(() => void result.current.saved());
    act(() => result.current.setBlocks([first.blocks[0], line("b", "mine")]));
    await waitFor(() => expect(only(store)[0]?.draft.title).toBeDefined());
    at.set({ blocks: [first.blocks[0], line("b", "theirs")] });
    // Past the record that was due for what was typed.
    await act(() => new Promise((done) => setTimeout(done, 600)));
    await act(async () => at.release());
    await waitFor(() => expect(result.current.save).toBe("conflict"));
    await waitFor(() => expect(only(store)[0].draft.title).toBeUndefined());
    expect(texts(only(store)[0])).toEqual(["mine"]);
  });

  it("says where it is too large to keep", async () => {
    const store = memory();
    store.keep.mockResolvedValue("full");
    const at = server(store);
    const { result } = await open(at.window());
    at.hold();
    act(() => result.current.setBlocks(added("typed")));
    await waitFor(() => expect(result.current.kept).toBe("full"));
    await act(async () => at.release());
  });

  it("says where it is not kept, as the store fails", async () => {
    const store = memory();
    store.keep.mockRejectedValue(new Error("quota"));
    const at = server(store);
    const { result } = await open(at.window());
    at.hold();
    act(() => result.current.setBlocks(added("typed")));
    act(() => void result.current.saved());
    await waitFor(() => expect(result.current.kept).toBe("off"));
    await act(async () => at.release());
    expect(at.lines()).toContain("typed");
  });
});

describe("putting a record back", () => {
  it("sends it when the page is opened, and deletes it", async () => {
    const store = memory();
    await left(store, "r1", { blocks: added("restored") });
    const at = server(store);
    await open(at.window());
    await waitFor(() => expect(store.records.size).toBe(0));
    expect(at.lines()).toEqual(["untouched", "second", "restored"]);
  });

  it("takes the records once the store has heard the page may be written", async () => {
    const store = memory();
    await left(store, "r1", { blocks: added("restored") });
    let heard = () => {};
    store.access.mockImplementationOnce(
      () => new Promise<void>((done) => (heard = done)),
    );
    const at = server(store);
    await open(at.window());
    expect(store.take).not.toHaveBeenCalled();
    act(() => heard());
    await waitFor(() => expect(store.records.size).toBe(0));
  });

  it("puts a line once where the write was taken and more typed", async () => {
    const store = memory();
    const at = server(store);
    const { result } = await open(at.window());
    at.hold();
    act(() => result.current.setBlocks(added("one")));
    act(() => void result.current.saved());
    act(() => result.current.setBlocks(added("one", "two")));
    await waitFor(() =>
      expect(
        texts(only(store)[0] ?? ({ draft: { runs: [] } } as never)),
      ).toEqual(["one", "two"]),
    );
    // The server took the first write, and the window died before its
    // answer: another opens the page.
    at.set({ blocks: added("one") });
    at.changePage.mockImplementation(async (_, change, over) => {
      expect(over).toBe(at.page().version);
      at.set(change);
      return structuredClone(at.page());
    });
    await open(at.window());
    await waitFor(() =>
      expect(at.lines()).toEqual(["untouched", "second", "one", "two"]),
    );
  });

  it("puts the next record after the server took the one before", async () => {
    const store = memory();
    await left(store, "r1", { blocks: added("one") });
    await left(store, "r2", { title: "Renamed" });
    const at = server(store);
    at.hold();
    await open(at.window());
    await waitFor(() => expect(at.changePage).toHaveBeenCalledTimes(1));
    expect([...store.records.keys()]).toEqual(["r1", "r2"]);
    await act(async () => at.release());
    await waitFor(() => expect(store.records.size).toBe(0));
    expect(at.page().title).toBe("Renamed");
    expect(at.lines()).toContain("one");
  });

  it("drops each record though the store is slow to write", async () => {
    const store = memory();
    const quick = store.keep.getMockImplementation()!;
    store.keep.mockImplementation(async (w) => {
      await new Promise((done) => setTimeout(done, 30));
      return quick(w);
    });
    await left(store, "r1", { blocks: added("one") });
    await left(store, "r2", { title: "Renamed" });
    const at = server(store);
    await open(at.window());
    await waitFor(() => expect(at.page().title).toBe("Renamed"));
    await new Promise((done) => setTimeout(done, 150));
    expect([...store.records.keys()]).toEqual([]);
  });

  it("shows what has no place, and keeps it until discarded", async () => {
    const store = memory();
    await left(store, "r1", {
      blocks: [first.blocks[0], line("b", "mine")],
    });
    const at = server(store);
    at.set({ blocks: [first.blocks[0], line("b", "theirs")] });
    const { result } = await open(at.window());
    await waitFor(() => expect(result.current.unplaced).toHaveLength(1));
    expect(result.current.unplaced[0].lines).toEqual(["mine"]);
    expect(at.changePage).not.toHaveBeenCalled();
    // What is typed afterwards goes in a record of its own.
    at.hold();
    act(() =>
      result.current.setBlocks([
        ...result.current.page!.blocks,
        line("c", "x"),
      ]),
    );
    await waitFor(() => expect(store.records.size).toBe(2));
    await act(async () => at.release());
    await waitFor(() => expect([...store.records.keys()]).toEqual(["r1"]));
    act(() => result.current.unplaced[0].discard());
    expect(result.current.unplaced).toHaveLength(0);
    await waitFor(() => expect(store.records.size).toBe(0));
  });

  it("keeps the record of a title with no place beside its body", async () => {
    const store = memory();
    await left(store, "r1", { title: "Mine", blocks: added("one") });
    const at = server(store);
    at.set({ title: "Theirs" });
    const { result } = await open(at.window());
    await waitFor(() => expect(at.lines()).toContain("one"));
    await waitFor(() => expect([...store.records.keys()]).toEqual(["r1"]));
    expect(result.current.unplaced[0].title).toBe("Mine");
    expect(at.page().title).toBe("Theirs");
  });

  it("sends nothing onto a page in the trash", async () => {
    const store = memory();
    await left(store, "r1", { blocks: added("one") });
    const at = server(store, { ...first, trashed: true });
    const { result } = await open(at.window());
    await waitFor(() => expect(result.current.unplaced).toHaveLength(1));
    expect(at.changePage).not.toHaveBeenCalled();
    expect(store.records.size).toBe(1);
  });

  it("puts a record this window holds once", async () => {
    const store = memory();
    const at = server(store);
    const port = at.window();
    const one = await open(port);
    at.refuse(503);
    act(() => one.result.current.setBlocks(added("typed")));
    await waitFor(() => expect(store.records.size).toBe(1));
    one.unmount();
    at.refuse(null);
    await open(port);
    await waitFor(() => expect(at.lines()).toContain("typed"));
    await waitFor(() => expect(store.records.size).toBe(0));
    expect(at.lines().filter((t) => t === "typed")).toHaveLength(1);
  });

  it("drops a record the page already holds", async () => {
    const store = memory();
    await left(store, "r1", { blocks: added("one") });
    const at = server(store);
    at.set({ blocks: added("one") });
    await open(at.window());
    await waitFor(() => expect(store.records.size).toBe(0));
    expect(at.changePage).not.toHaveBeenCalled();
  });

  it("leaves a record another opening is writing", async () => {
    const store = memory();
    const at = server(store);
    const port = at.window();
    const one = await open(port);
    at.unwritable();
    act(() => one.result.current.setBlocks(added("typed")));
    await waitFor(() => expect(one.result.current.save).toBe("failed"));
    await waitFor(() => expect(store.records.size).toBe(1));
    const two = await open(port);
    await waitFor(() => expect(store.take).toHaveBeenCalledTimes(2));
    await new Promise((done) => setTimeout(done, 50));
    expect(two.result.current.page!.blocks.map((b) => b.text)).toEqual([
      "untouched",
      "second",
    ]);
  });
});

describe("access to what is kept", () => {
  it("is neither taken nor sent where the role cannot write", async () => {
    const store = memory();
    await left(store, "r1", { blocks: added("one") });
    const at = server(store);
    at.role("view");
    await open(at.window());
    expect(store.access).toHaveBeenCalledWith("p", false);
    expect(store.take).not.toHaveBeenCalled();
    expect(at.changePage).not.toHaveBeenCalled();
  });

  it("is told of a page that answers 403 and 404, not 401 or 503", async () => {
    for (const [status, told] of [
      [403, true],
      [404, true],
      [401, false],
      [503, false],
    ] as const) {
      const store = memory();
      const at = server(store);
      at.refuse(status);
      const port = at.window();
      const { result, unmount } = renderHook(() => usePage(port, "p"));
      await waitFor(() => expect(result.current.fault).not.toBeNull());
      expect(store.access.mock.calls).toEqual(told ? [["p", false]] : []);
      unmount();
    }
  });

  it("is told of a write refused, and drops it as discarded", async () => {
    const store = memory();
    const at = server(store);
    const port = at.window();
    const { result } = await open(port);
    expect(store.access).toHaveBeenLastCalledWith("p", true);
    at.refuse(403);
    act(() => result.current.setBlocks(added("typed")));
    await waitFor(() =>
      expect(store.access).toHaveBeenLastCalledWith("p", false),
    );
    await waitFor(() => expect(store.records.size).toBe(1));
    expect(stranded(port)).toHaveLength(1);
    act(() => discard(port, "p"));
    await waitFor(() => expect(store.records.size).toBe(0));
  });

  it("is told the page is writable again once a write is taken", async () => {
    const store = memory();
    const at = server(store);
    const { result } = await open(at.window());
    at.refuse(403);
    act(() => result.current.setBlocks(added("typed")));
    await waitFor(() =>
      expect(store.access).toHaveBeenLastCalledWith("p", false),
    );
    at.refuse(null);
    store.access.mockClear();
    await act(() => result.current.retry());
    await waitFor(() => expect(result.current.save).toBe("saved"));
    expect(store.access.mock.calls).toEqual([["p", true]]);
  });

  it("is told the same where the retry has nothing left to write", async () => {
    const store = memory();
    const at = server(store);
    const { result } = await open(at.window());
    at.refuse(503);
    act(() => result.current.setBlocks(added("typed")));
    await waitFor(() => expect(result.current.save).toBe("failed"));
    // The write had arrived after all, and only its answer was lost.
    at.set({ blocks: [...first.blocks, ...added("typed").slice(2)] });
    at.refuse(null);
    store.access.mockClear();
    await act(() => result.current.retry());
    await waitFor(() => expect(result.current.save).toBe("saved"));
    expect(store.access).toHaveBeenCalledWith("p", true);
  });

  it("says it is not kept once a refusal read again is confirmed", async () => {
    const store = memory();
    const at = server(store);
    const { result } = await open(at.window());
    at.refuse(503);
    act(() => result.current.setBlocks(added("typed")));
    await waitFor(() => expect(result.current.kept).toBe("kept"));

    at.refuse(403);
    store.access.mockImplementation(async (_, writes) => {
      if (writes) return false;
      store.records.clear();
      return true;
    });
    await act(() => result.current.retry());
    await waitFor(() => expect(result.current.kept).toBe("off"));

    // Nothing of it is written again while the page stays refused.
    store.keep.mockClear();
    vi.spyOn(document, "visibilityState", "get").mockReturnValue("hidden");
    act(() => {
      document.dispatchEvent(new Event("visibilitychange"));
    });
    await new Promise((done) => setTimeout(done, 50));
    expect(store.keep).not.toHaveBeenCalled();
    expect(store.records.size).toBe(0);
    vi.restoreAllMocks();
  });

  it("is told of a page lost while open, and of a retry refused", async () => {
    const store = memory();
    const at = server(store);
    const { result } = await open(at.window());
    at.refuse(503);
    act(() => result.current.setBlocks(added("typed")));
    await waitFor(() => expect(result.current.save).toBe("failed"));
    at.refuse(403);
    store.access.mockClear();
    await act(() => result.current.retry());
    // Told after the record that is being written.
    await waitFor(() =>
      expect(store.access.mock.calls).toEqual([["p", false]]),
    );
    store.access.mockClear();
    act(() => at.lose());
    expect(store.access.mock.calls).toEqual([["p", false]]);
    expect(store.records.size).toBe(1);
  });

  it("leaves the records of an account signed out to the store", async () => {
    const store = memory();
    const at = server(store);
    const port = at.window();
    const { result } = await open(port);
    at.refuse(503);
    act(() => result.current.setBlocks(added("typed")));
    await waitFor(() => expect(store.records.size).toBe(1));
    store.keep.mockClear();
    act(() => dropAll(port));
    vi.spyOn(document, "visibilityState", "get").mockReturnValue("hidden");
    act(() => {
      document.dispatchEvent(new Event("visibilitychange"));
    });
    await new Promise((done) => setTimeout(done, 600));
    expect(store.keep).not.toHaveBeenCalled();
    expect(store.drop).not.toHaveBeenCalled();
    vi.restoreAllMocks();
  });
});

describe("the pages with unsaved writing", () => {
  it("lists them, sends nothing, and discards one", async () => {
    const store = memory();
    await left(store, "r1", { blocks: added("one") });
    const at = server(store);
    const port = at.window();
    const { result } = renderHook(() => useUnsaved(port));
    await waitFor(() =>
      expect(result.current.pages.map((p) => p.page)).toEqual(["p"]),
    );
    expect(at.changePage).not.toHaveBeenCalled();
    await act(() => result.current.discard("p"));
    await waitFor(() => expect(result.current.pages).toEqual([]));
    expect(store.records.size).toBe(0);
  });
});

describe("closing on what cannot be written", () => {
  async function unsent(store: Store) {
    const at = server(store);
    const port = at.window();
    const { result } = await open(port);
    at.refuse(503);
    act(() => result.current.setBlocks(added("typed")));
    await waitFor(() => expect(result.current.save).toBe("failed"));
    return { at, port, result };
  }

  it("is safe once the store holds all of it", async () => {
    const store = memory();
    const { port } = await unsent(store);
    store.records.clear();
    await expect(noteAll(port)).resolves.toBe(true);
    expect(texts(only(store)[0])).toEqual(["typed"]);
  });

  it("is not where the store takes it not", async () => {
    const store = memory();
    store.keep.mockResolvedValue("full");
    const { port } = await unsent(store);
    await expect(noteAll(port)).resolves.toBe(false);
  });

  it("is not where the port has no store", async () => {
    const { port } = await unsent(memory());
    await expect(noteAll({ ...port, drafts: undefined })).resolves.toBe(false);
  });

  it("is not where the server refused the person the page", async () => {
    const store = memory();
    const at = server(store);
    const port = at.window();
    const { result } = await open(port);
    at.refuse(403);
    act(() => result.current.setBlocks(added("typed")));
    await waitFor(() => expect(result.current.save).not.toBe("saved"));
    await waitFor(() => expect(store.access).toHaveBeenCalledWith("p", false));
    await expect(noteAll(port)).resolves.toBe(false);
  });
});

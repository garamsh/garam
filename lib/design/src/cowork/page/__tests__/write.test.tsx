import { act, renderHook, waitFor } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

import { makePage } from "../../../testing/cowork";
import type { Page } from "../../port/model";
import type { CoworkPort } from "../../port/port";
import {
  discard,
  dropAll,
  holdsAny,
  keepAll,
  lose,
  onHolding,
  stranded,
  usePage,
} from "../use-page";

const first = makePage("p", { title: "First", version: 3 });

// A port that keeps the pages it is written and answers with the next
// version, as the server does; `hold` makes it wait for the test, and
// `theirs` is another writer's change.
function portFor(pages: Page[] = [first]) {
  const held: (() => void)[] = [];
  let hold = false;
  const server = new Map(pages.map((p) => [p.id, { ...p }]));
  const changePage = vi.fn(
    async (
      id: string,
      change: { title?: string; blocks?: Page["blocks"] },
      over: number,
    ) => {
      const was = server.get(id)!;
      if (over !== was.version) throw new Error("stale");
      if (hold) await new Promise<void>((done) => held.push(done));
      const next = {
        ...was,
        ...change,
        version: was.version + 1,
        at: 42,
        by: "me",
      };
      server.set(id, next);
      return next as Page;
    },
  );
  const port = {
    getPage: vi.fn(async (id: string) => ({ ...server.get(id)! })),
    roleOn: vi.fn(async () => "edit"),
    listShares: vi.fn(async () => []),
    openLive: vi.fn(() => ({ close: vi.fn() })),
    changePage,
  } as unknown as CoworkPort;
  return {
    port,
    changePage,
    server,
    hold: () => {
      hold = true;
    },
    release: () => {
      hold = false;
      held.splice(0).forEach((done) => done());
    },
    // Another writer's change, which the person's page has not seen.
    theirs: (change: Partial<Page>, id = "p") => {
      const was = server.get(id)!;
      server.set(id, { ...was, ...change, version: was.version + 5 });
    },
  };
}

const line = (id: string, text: string) => ({
  id,
  type: "p" as const,
  text,
  by: "me",
});

const open = async (port: CoworkPort) => {
  const hook = renderHook(({ id }) => usePage(port, id), {
    initialProps: { id: "p" },
  });
  await waitFor(() => expect(hook.result.current.page).not.toBeNull());
  return hook;
};

// A server that keeps a title without the spaces around it and refuses
// a write that changes nothing.
function trimming() {
  const made = portFor();
  const keep = made.changePage.getMockImplementation()!;
  made.changePage.mockImplementation(async (id, change, over) => {
    const title = change.title?.trim();
    if (title === made.server.get(id)!.title && !change.blocks)
      throw Object.assign(new Error("this changes nothing"), {
        code: "document.no_change",
      });
    return keep(id, { ...change, ...(title !== undefined && { title }) }, over);
  });
  return made;
}

describe("a title written with spaces around it", () => {
  it("is saved where the server says a space changes nothing, and what follows is written", async () => {
    const { port, server } = trimming();
    const { result } = await open(port);

    act(() => result.current.setTitle("First "));
    await waitFor(() => expect(port.changePage).toHaveBeenCalledTimes(1));
    await waitFor(() => expect(result.current.save).toBe("saved"));
    expect(result.current.page?.title).toBe("First ");
    expect(holdsAny(port)).toBe(false);

    act(() => result.current.setTitle("First day"));
    await waitFor(() => expect(server.get("p")?.title).toBe("First day"));
    await waitFor(() => expect(result.current.save).toBe("saved"));
  });

  it("stays as it was typed when the server answers it without them, or is read again", async () => {
    const { port, server, theirs } = trimming();
    const { result } = await open(port);

    act(() => result.current.setTitle("Next "));
    await waitFor(() => expect(server.get("p")?.title).toBe("Next"));
    await waitFor(() => expect(result.current.save).toBe("saved"));
    expect(result.current.page?.title).toBe("Next ");

    theirs({ blocks: [line("b", "theirs")] });
    await act(() => result.current.reread());
    expect(result.current.page).toMatchObject({
      title: "Next ",
      blocks: [{ text: "theirs" }],
    });
  });

  it("is no conflict where more was typed before the answer", async () => {
    const { port, server, hold, release } = trimming();
    const { result } = await open(port);
    hold();
    act(() => result.current.setTitle("Next "));
    await waitFor(() => expect(result.current.save).toBe("saving"));
    act(() => result.current.setTitle("Next day"));
    act(() => release());

    await waitFor(() => expect(server.get("p")?.title).toBe("Next day"));
    await waitFor(() => expect(result.current.save).toBe("saved"));
    expect(result.current.conflict).toBeNull();
    expect(result.current.page?.title).toBe("Next day");
  });
});

describe("writing a page through the port", () => {
  it("tells that writing is held as it is typed, before anything is sent", async () => {
    const { port, changePage } = portFor();
    const { result } = await open(port);
    const heard: [boolean, number][] = [];
    const off = onHolding(() =>
      heard.push([holdsAny(port), changePage.mock.calls.length]),
    );
    act(() =>
      result.current.setBlocks([
        { id: "b", type: "p" as const, text: "hi", by: "me" },
      ]),
    );
    off();
    expect(heard[0]).toEqual([true, 0]);
  });

  it("tells that writing is held while a write of the app's own is out", async () => {
    const { port } = portFor();
    const { result } = await open(port);
    const heard: boolean[] = [];
    const off = onHolding(() => heard.push(holdsAny(port)));
    let done!: (page: Page) => void;
    let wrote!: Promise<void>;
    await act(async () => {
      wrote = result.current.afterSaves(
        () => new Promise<Page>((answer) => (done = answer)),
      );
    });
    expect(heard).toEqual([true]);
    await act(async () => {
      done(first);
      await wrote;
    });
    off();
  });

  it("shows the title at once and keeps it over the page's version", async () => {
    const { port, changePage } = portFor();
    const { result } = await open(port);
    act(() => result.current.setTitle("Second"));
    expect(result.current.page?.title).toBe("Second");
    await waitFor(() => expect(result.current.save).toBe("saved"));
    expect(changePage).toHaveBeenCalledWith("p", { title: "Second" }, 3);
    expect(result.current.page?.version).toBe(4);
  });

  it("writes the lines the same way, and the next write goes over the answered version", async () => {
    const { port, changePage } = portFor();
    const { result } = await open(port);
    const blocks = [{ id: "b", type: "p" as const, text: "hi", by: "me" }];
    act(() => result.current.setBlocks(blocks));
    await waitFor(() => expect(result.current.save).toBe("saved"));
    act(() => result.current.setTitle("Next"));
    await waitFor(() => expect(changePage).toHaveBeenCalledTimes(2));
    expect(changePage.mock.calls[0]).toEqual(["p", { blocks }, 3]);
    expect(changePage.mock.calls[1]).toEqual(["p", { title: "Next" }, 4]);
  });

  it("joins what is typed while a write is out into one write after it", async () => {
    const { port, changePage, hold, release } = portFor();
    const { result } = await open(port);
    hold();
    act(() => result.current.setTitle("A"));
    await waitFor(() => expect(result.current.save).toBe("saving"));
    act(() => result.current.setTitle("AB"));
    act(() => result.current.setTitle("ABC"));
    expect(result.current.page?.title).toBe("ABC");
    expect(changePage).toHaveBeenCalledTimes(1);
    act(() => release());
    await waitFor(() => expect(changePage).toHaveBeenCalledTimes(2));
    expect(changePage.mock.calls[1]).toEqual(["p", { title: "ABC" }, 4]);
    await waitFor(() => expect(result.current.save).toBe("saved"));
    expect(result.current.page?.title).toBe("ABC");
  });

  it("says the save failed where the port refuses, and sends the same words again on retry", async () => {
    const { port, changePage, theirs } = portFor();
    const { result } = await open(port);
    theirs({});
    act(() => result.current.setTitle("Mine"));
    await waitFor(() => expect(result.current.save).toBe("failed"));
    expect(result.current.page?.title).toBe("Mine");
    await act(async () => {
      await result.current.retry();
    });
    await waitFor(() => expect(result.current.save).toBe("saved"));
    expect(changePage).toHaveBeenLastCalledWith("p", { title: "Mine" }, 8);
  });

  it("does not let what the server says overwrite what is not yet kept", async () => {
    const { port, hold } = portFor();
    let push: (p: Page) => void = () => {};
    (port.openLive as ReturnType<typeof vi.fn>).mockImplementation(
      (_id: string, onChange: (p: Page) => void) => {
        push = onChange;
        return { close: vi.fn() };
      },
    );
    const { result } = await open(port);
    hold();
    act(() => result.current.setTitle("Mine"));
    act(() => push({ ...first, title: "Theirs", version: 9 }));
    expect(result.current.page?.title).toBe("Mine");
  });

  it("reads again, once what was typed is kept, what it was told of meanwhile", async () => {
    const { port, hold, release, server } = portFor();
    let push: (p: Page) => void = () => {};
    (port.openLive as ReturnType<typeof vi.fn>).mockImplementation(
      (_id: string, onChange: (p: Page) => void) => {
        push = onChange;
        return { close: vi.fn() };
      },
    );
    const { result } = await open(port);
    hold();
    act(() => result.current.setTitle("Mine"));
    act(() => push({ ...first, commentsState: { open: 1, revision: 2 } }));
    const get = vi.mocked(port.getPage);
    get.mockImplementation(async (id) => ({
      ...server.get(id)!,
      commentsState: { open: 1, revision: 2 },
    }));
    act(() => release());

    await waitFor(() =>
      expect(result.current.page?.commentsState?.revision).toBe(2),
    );
    expect(result.current.page?.title).toBe("Mine");
  });

  it("keeps both a title and lines typed while a write is out, for the one write after it", async () => {
    const { port, changePage, hold, release } = portFor();
    const { result } = await open(port);
    hold();
    act(() => result.current.setTitle("A"));
    await waitFor(() => expect(result.current.save).toBe("saving"));
    const blocks = [{ id: "b", type: "p" as const, text: "hi", by: "me" }];
    act(() => result.current.setBlocks(blocks));
    act(() => result.current.setTitle("B"));
    act(() => release());
    await waitFor(() => expect(changePage).toHaveBeenCalledTimes(2));
    expect(changePage.mock.calls[1]).toEqual(["p", { title: "B", blocks }, 4]);
  });
});

describe("a page changed under the writer", () => {
  const two = makePage("p", {
    version: 3,
    blocks: [line("a", "one"), line("b", "two")],
  });

  it("puts the person's change onto what another writer left, a line at a time, on retry", async () => {
    const { port, changePage, theirs } = portFor([two]);
    const { result } = await open(port);
    theirs({ blocks: [line("a", "one"), line("b", "two, by them")] });
    act(() =>
      result.current.setBlocks([line("a", "one, by me"), line("b", "two")]),
    );
    await waitFor(() => expect(result.current.save).toBe("failed"));
    await act(async () => {
      await result.current.retry();
    });
    await waitFor(() => expect(result.current.save).toBe("saved"));
    expect(changePage).toHaveBeenLastCalledWith(
      "p",
      { blocks: [line("a", "one, by me"), line("b", "two, by them")] },
      8,
    );
    expect(result.current.page?.blocks.map((b) => b.text)).toEqual([
      "one, by me",
      "two, by them",
    ]);
  });

  it("keeps a line the other writer added, and one the person added beside it", async () => {
    const { port, changePage, theirs } = portFor([two]);
    const { result } = await open(port);
    theirs({
      blocks: [line("a", "one"), line("b", "two"), line("t", "theirs")],
    });
    act(() =>
      result.current.setBlocks([
        line("a", "one"),
        line("m", "mine"),
        line("b", "two"),
      ]),
    );
    await waitFor(() => expect(result.current.save).toBe("failed"));
    await act(async () => {
      await result.current.retry();
    });
    await waitFor(() => expect(result.current.save).toBe("saved"));
    const sent = changePage.mock.calls.at(-1)![1].blocks!;
    expect(sent.map((b) => b.id)).toEqual(["a", "m", "b", "t"]);
  });

  it("shows a line both changed instead of overwriting it, and sends the person's words only when they keep them", async () => {
    const { port, changePage, server, theirs } = portFor([two]);
    const { result } = await open(port);
    theirs({ blocks: [line("a", "one, by them"), line("b", "two")] });
    act(() =>
      result.current.setBlocks([line("a", "one, by me"), line("b", "two")]),
    );
    await waitFor(() => expect(result.current.save).toBe("failed"));
    await act(async () => {
      await result.current.retry();
    });
    await waitFor(() => expect(result.current.save).toBe("conflict"));
    expect(result.current.conflict?.blocks).toEqual([
      {
        id: "a",
        mine: line("a", "one, by me"),
        theirs: line("a", "one, by them"),
      },
    ]);
    // Their words stay on the screen and on the server until it is decided.
    expect(result.current.page?.blocks[0].text).toBe("one, by them");
    expect(changePage).toHaveBeenCalledTimes(1);

    act(() => result.current.resolve("mine"));
    await waitFor(() => expect(result.current.save).toBe("saved"));
    expect(changePage).toHaveBeenLastCalledWith(
      "p",
      { blocks: [line("a", "one, by me"), line("b", "two")] },
      8,
    );
    expect(server.get("p")?.blocks[0].text).toBe("one, by me");
    expect(result.current.conflict).toBeNull();
  });

  it("writes nothing where the person keeps the other writer's words", async () => {
    const { port, changePage, theirs } = portFor([two]);
    const { result } = await open(port);
    theirs({ title: "Theirs" });
    act(() => result.current.setTitle("Mine"));
    await waitFor(() => expect(result.current.save).toBe("failed"));
    await act(async () => {
      await result.current.retry();
    });
    await waitFor(() => expect(result.current.save).toBe("conflict"));
    expect(result.current.conflict?.title).toEqual({
      mine: "Mine",
      theirs: "Theirs",
    });
    act(() => result.current.resolve("theirs"));
    expect(result.current.save).toBe("saved");
    expect(result.current.page?.title).toBe("Theirs");
    expect(changePage).toHaveBeenCalledTimes(1);
  });

  it("keeps the other writer's lines from the answer on the screen beside what was typed meanwhile", async () => {
    const { port, changePage, server } = portFor([two]);
    let answer: (p: Page) => void = () => {};
    changePage.mockImplementationOnce(
      () => new Promise<Page>((done) => (answer = done)),
    );
    const { result } = await open(port);
    act(() => result.current.setTitle("A"));
    await waitFor(() => expect(result.current.save).toBe("saving"));
    act(() =>
      result.current.setBlocks([line("a", "one, typed"), line("b", "two")]),
    );
    await act(async () => {
      const held: Page = {
        ...two,
        title: "A",
        version: 4,
        blocks: [line("a", "one"), line("b", "two"), line("t", "theirs")],
      };
      server.set("p", held);
      answer(held);
    });
    await waitFor(() => expect(result.current.save).toBe("saved"));
    expect(result.current.page?.blocks.map((b) => b.text)).toEqual([
      "one, typed",
      "two",
      "theirs",
    ]);
    expect(changePage.mock.calls[1][1].blocks?.map((b) => b.id)).toEqual([
      "a",
      "b",
      "t",
    ]);
  });
});

describe("moving to another page while a write is out", () => {
  it("shows the other page, and writes it over its own version, whatever the first write answers", async () => {
    const other = makePage("q", { version: 6, title: "Other" });
    const { port, changePage, hold, release } = portFor([first, other]);
    const hook = renderHook(({ id }) => usePage(port, id), {
      initialProps: { id: "p" },
    });
    await waitFor(() => expect(hook.result.current.page?.id).toBe("p"));
    hold();
    act(() => hook.result.current.setTitle("Typed on p"));
    await waitFor(() => expect(hook.result.current.save).toBe("saving"));

    hook.rerender({ id: "q" });
    // Until the other page is read, the first is not shown as it.
    expect(hook.result.current.page).toBeNull();
    await waitFor(() => expect(hook.result.current.page?.id).toBe("q"));
    act(() => release());
    await waitFor(() => expect(changePage).toHaveBeenCalledTimes(1));
    await act(async () => {});
    expect(hook.result.current.page).toMatchObject({
      id: "q",
      title: "Other",
      version: 6,
    });

    act(() => hook.result.current.setTitle("Typed on q"));
    await waitFor(() => expect(changePage).toHaveBeenCalledTimes(2));
    expect(changePage.mock.calls[0]).toEqual(["p", { title: "Typed on p" }, 3]);
    expect(changePage.mock.calls[1]).toEqual(["q", { title: "Typed on q" }, 6]);
    await waitFor(() => expect(hook.result.current.save).toBe("saved"));
  });

  it("still sends to the first page what was typed there while its write was out", async () => {
    const other = makePage("q", { version: 6 });
    const { port, changePage, server, hold, release } = portFor([first, other]);
    const hook = renderHook(({ id }) => usePage(port, id), {
      initialProps: { id: "p" },
    });
    await waitFor(() => expect(hook.result.current.page?.id).toBe("p"));
    hold();
    act(() => hook.result.current.setTitle("Typed"));
    await waitFor(() => expect(hook.result.current.save).toBe("saving"));
    act(() => hook.result.current.setTitle("Typed on p"));
    hook.rerender({ id: "q" });
    await waitFor(() => expect(hook.result.current.page?.id).toBe("q"));
    act(() => release());
    await waitFor(() => expect(server.get("p")?.title).toBe("Typed on p"));
    expect(changePage.mock.calls.map((c) => c[0])).toEqual(["p", "p"]);
    expect(server.get("q")?.title).toBe("q");
  });
});

describe("a screen taken down and brought back over the same port", () => {
  it("opens the page once the write still out has landed, with what was typed", async () => {
    const { port, changePage, hold, release } = portFor();
    const before = await open(port);
    hold();
    act(() => before.result.current.setTitle("Typed"));
    await waitFor(() => expect(before.result.current.save).toBe("saving"));
    before.unmount();

    const after = renderHook(() => usePage(port, "p"));
    await act(async () => {});
    expect(after.result.current.page).toBeNull();
    act(() => release());
    await waitFor(() =>
      expect(after.result.current.page).toMatchObject({
        title: "Typed",
        version: 4,
      }),
    );
    expect(changePage).toHaveBeenCalledTimes(1);
  });

  it("writes on closing what a page left behind holds, and says where it cannot", async () => {
    const { port, changePage, server } = portFor();
    const hook = await open(port);
    changePage.mockRejectedValue(new TypeError("offline"));
    act(() => hook.result.current.setTitle("Offline"));
    await waitFor(() => expect(hook.result.current.save).toBe("offline"));
    hook.unmount();
    await act(async () => {
      expect(await keepAll(port)).toBe(false);
    });

    changePage.mockImplementation(async (id, change) => {
      const next = { ...server.get(id)!, ...change, version: 4 } as Page;
      server.set(id, next);
      return next;
    });
    await act(async () => {
      expect(await keepAll(port)).toBe(true);
    });
    expect(server.get("p")?.title).toBe("Offline");
  });
});

describe("closing while a write of the app's own is out", () => {
  it.each(["on the screen", "left behind"])(
    "waits for it and what follows it, of a page %s",
    async (where) => {
      const { port, server } = portFor();
      const hook = await open(port);
      let release = () => {};
      const out = new Promise<void>((done) => (release = done));
      let written = Promise.resolve();
      await act(async () => {
        written = hook.result.current.afterSaves(
          async () => {
            await out;
            return { ...server.get("p")! };
          },
          () => ({ title: "Followed" }),
        );
      });
      if (where === "left behind") hook.unmount();
      expect(holdsAny(port)).toBe(true);

      let kept: boolean | undefined;
      const closing = keepAll(port).then((all) => (kept = all));
      await act(async () => {});
      expect(kept).toBeUndefined();

      await act(async () => {
        release();
        await written;
        await closing;
      });
      expect(kept).toBe(true);
      expect(server.get("p")?.title).toBe("Followed");
    },
  );
});

describe("a page the person may no longer read", () => {
  it("is taken off the screen with what waited to be written", async () => {
    const { port, changePage } = portFor();
    let lost = (_: Error) => {};
    vi.mocked(port.openLive).mockImplementation((_id, _on, onLost) => {
      lost = onLost!;
      return { close: vi.fn() };
    });
    const { result } = await open(port);
    changePage.mockRejectedValue(new TypeError("offline"));
    act(() => result.current.setTitle("Unsent"));
    await waitFor(() => expect(result.current.save).toBe("offline"));

    act(() => lost(new Error("denied")));

    expect(result.current.page).toBeNull();
    expect(result.current.fault?.message).toBe("denied");
    // What was written stays to be copied until the person gives it up.
    expect(stranded(port).map((s) => [s.id, s.title])).toEqual([
      [expect.any(String), "Unsent"],
    ]);
    await act(async () => expect(await keepAll(port)).toBe(false));
    discard(port, stranded(port)[0].id);
    await act(async () => expect(await keepAll(port)).toBe(true));
  });

  it("stays off the screen when a write that was out is kept after all", async () => {
    const { port, changePage } = portFor();
    let lost = (_: Error) => {};
    vi.mocked(port.openLive).mockImplementation((_id, _on, onLost) => {
      lost = onLost!;
      return { close: vi.fn() };
    });
    const { result } = await open(port);
    let answer = (_: Page) => {};
    changePage.mockImplementation(
      () => new Promise<Page>((done) => (answer = done)),
    );
    const was = result.current.page!;
    act(() => result.current.setTitle("Out"));

    act(() => lost(new Error("denied")));
    await act(async () =>
      answer({ ...was, title: "Out", version: was.version + 1 }),
    );

    expect(result.current.page).toBeNull();
  });

  it("keeps a refused write of a page now out of reach to be copied", async () => {
    const { port, changePage } = portFor();
    const { result } = await open(port);
    changePage.mockRejectedValue(
      Object.assign(new Error("gone"), { status: 404 }),
    );

    act(() => result.current.setTitle("Too late"));

    await waitFor(() =>
      expect(stranded(port).map((s) => s.title)).toEqual(["Too late"]),
    );
    act(() => dropAll(port));
    expect(stranded(port)).toEqual([]);
    expect(holdsAny(port)).toBe(false);
  });
});

describe("writing left behind on a page then lost", () => {
  const leftOffline = async () => {
    const made = portFor();
    const screen = await open(made.port);
    made.changePage.mockRejectedValue(new TypeError("offline"));
    act(() => screen.result.current.setTitle("Left behind"));
    await waitFor(() => expect(screen.result.current.save).toBe("offline"));
    await act(async () => screen.unmount());
    expect(stranded(made.port)).toEqual([]);
    return made.port;
  };
  const titles = (port: CoworkPort) => stranded(port).map((s) => s.title);

  it("is to be copied or given up where the page does not open again", async () => {
    const port = await leftOffline();
    vi.mocked(port.getPage).mockRejectedValue(refusal(404));

    const { result } = renderHook(() => usePage(port, "p"));

    await waitFor(() => expect(result.current.fault).toBeTruthy());
    expect(titles(port)).toEqual(["Left behind"]);
    act(() => discard(port, "p"));
    expect(holdsAny(port)).toBe(false);
  });

  it("waits to be written where the page could not be read for now", async () => {
    const port = await leftOffline();
    vi.mocked(port.getPage).mockRejectedValue(refusal(500));

    const { result } = renderHook(() => usePage(port, "p"));

    await waitFor(() => expect(result.current.fault).toBeTruthy());
    expect(titles(port)).toEqual([]);
    expect(holdsAny(port)).toBe(true);
  });

  it("is stranded by a host that turns the person away unopened", async () => {
    const port = await leftOffline();

    lose(port, "p");

    expect(titles(port)).toEqual(["Left behind"]);
  });
});

describe("writing the person gives up on an open page", () => {
  it("is replaced by the page as it is read, which writes again or says why not", async () => {
    const { port, changePage } = portFor();
    const { result } = await open(port);
    changePage.mockRejectedValueOnce(refusal(403));
    act(() => result.current.setTitle("Refused"));
    await waitFor(() => expect(stranded(port)).toHaveLength(1));

    act(() => discard(port, "p"));
    await waitFor(() => expect(result.current.page?.title).toBe("First"));
    act(() => result.current.setTitle("Next"));
    await waitFor(() => expect(changePage).toHaveBeenCalledTimes(2));
    await waitFor(() => expect(result.current.save).toBe("saved"));
    expect(holdsAny(port)).toBe(false);

    vi.mocked(port.getPage).mockRejectedValue(refusal(404));
    act(() => discard(port, "p"));
    await waitFor(() => expect(result.current.fault).toBeTruthy());
    expect(result.current.page).toBeNull();
  });
});

describe("a page brought to another state elsewhere", () => {
  it("shows it, and the next write goes over its version", async () => {
    const { port, changePage } = portFor();
    const { result } = await open(port);
    act(() =>
      result.current.adopt({ ...first, title: "Restored", version: 9 }),
    );
    expect(result.current.page).toMatchObject({
      title: "Restored",
      version: 9,
    });
    act(() => result.current.setTitle("After"));
    await waitFor(() => expect(changePage).toHaveBeenCalled());
    expect(changePage).toHaveBeenLastCalledWith("p", { title: "After" }, 9);
  });
});

// A refusal as an app's port throws it.
const refusal = (status: number) =>
  Object.assign(new Error(`status ${status}`), { status });

describe("a page brought to another state while a write is out", () => {
  const two = makePage("p", {
    version: 3,
    blocks: [line("a", "one"), line("b", "two")],
  });

  it("puts the refused change onto that state, and overwrites none of it", async () => {
    const { port, changePage, server } = portFor([two]);
    let refuse: (e: Error) => void = () => {};
    changePage.mockImplementationOnce(
      () => new Promise<Page>((_, no) => (refuse = no)),
    );
    const { result } = await open(port);
    act(() =>
      result.current.setBlocks([line("a", "one, by me"), line("b", "two")]),
    );
    const theirs = {
      ...two,
      version: 9,
      blocks: [line("a", "one"), line("b", "two, restored"), line("c", "c")],
    };
    server.set("p", theirs);
    act(() => result.current.adopt(theirs));
    // Both are on the screen while the write is still out.
    expect(result.current.page?.blocks.map((b) => b.text)).toEqual([
      "one, by me",
      "two, restored",
      "c",
    ]);
    await act(async () => refuse(refusal(500)));
    await waitFor(() => expect(result.current.save).toBe("failed"));
    await act(() => result.current.retry());
    await waitFor(() => expect(result.current.save).toBe("saved"));
    expect(server.get("p")?.blocks.map((b) => b.text)).toEqual([
      "one, by me",
      "two, restored",
      "c",
    ]);
  });

  it("keeps what was typed before and after that state came", async () => {
    const { port, changePage, server } = portFor([two]);
    let answer: () => void = () => {};
    changePage.mockImplementationOnce(
      () =>
        new Promise<Page>((done) => {
          answer = () => done({ ...two, title: "T", version: 4 });
        }),
    );
    const { result } = await open(port);
    act(() => result.current.setTitle("T"));
    act(() => void result.current.saved());
    act(() =>
      result.current.setBlocks([line("a", "one, by me"), line("b", "two")]),
    );
    const theirs = {
      ...two,
      title: "T",
      version: 9,
      blocks: [line("a", "one"), line("b", "two, restored")],
    };
    server.set("p", theirs);
    act(() => result.current.adopt(theirs));
    await act(async () => answer());
    await waitFor(() => expect(result.current.save).toBe("saved"));
    expect(server.get("p")).toMatchObject({
      title: "T",
      blocks: [line("a", "one, by me"), line("b", "two, restored")],
    });
  });

  it("still asks which words to keep, and keeps what was typed meanwhile", async () => {
    const { port, server, theirs } = portFor([two]);
    const { result } = await open(port);
    theirs({ blocks: [line("a", "one, by them"), line("b", "two")] });
    act(() =>
      result.current.setBlocks([line("a", "one, by me"), line("b", "two")]),
    );
    await waitFor(() => expect(result.current.save).toBe("failed"));
    await act(() => result.current.retry());
    expect(result.current.save).toBe("conflict");
    act(() =>
      result.current.setBlocks([
        line("a", "one, by them"),
        line("b", "two, typed on"),
      ]),
    );
    expect(result.current.page?.blocks[1].text).toBe("two, typed on");
    const later = {
      ...server.get("p")!,
      title: "Restored",
      version: 20,
    };
    server.set("p", later);
    act(() => result.current.adopt(later));
    expect(result.current.save).toBe("conflict");
    act(() => result.current.resolve("mine"));
    await waitFor(() => expect(result.current.save).toBe("saved"));
    expect(server.get("p")).toMatchObject({
      title: "Restored",
      blocks: [line("a", "one, by me"), line("b", "two, typed on")],
    });
  });
});

describe("a write that is not kept", () => {
  it.each([
    ["denied", refusal(403)],
    ["stale", refusal(409)],
    ["offline", new TypeError("Failed to fetch")],
    ["offline", refusal(0)],
    ["failed", refusal(500)],
  ] as const)("is said to be %s for %s", async (said, error) => {
    const { port, changePage } = portFor();
    changePage.mockRejectedValueOnce(error);
    const { result } = await open(port);
    act(() => result.current.setTitle("Mine"));
    await waitFor(() => expect(result.current.save).toBe(said));
    expect(result.current.page?.title).toBe("Mine");
  });
});

describe("leaving a page that holds an edit not yet kept", () => {
  const other = makePage("q", { version: 6, title: "Other" });

  const failing = async () => {
    const all = portFor([first, other]);
    all.changePage.mockRejectedValueOnce(refusal(0));
    const hook = renderHook(({ id }) => usePage(all.port, id), {
      initialProps: { id: "p" },
    });
    await waitFor(() => expect(hook.result.current.page?.id).toBe("p"));
    act(() => hook.result.current.setTitle("Mine"));
    await waitFor(() => expect(hook.result.current.save).toBe("offline"));
    return { ...all, hook };
  };

  it("goes at once where all is kept", async () => {
    const { port } = portFor();
    const { result } = await open(port);
    const go = vi.fn();
    await act(() => result.current.leave(go));
    expect(go).toHaveBeenCalledTimes(1);
  });

  it("saves first, and then goes", async () => {
    const { hook, server } = await failing();
    const go = vi.fn(() => expect(server.get("p")?.title).toBe("Mine"));
    await act(() => hook.result.current.leave(go));
    expect(go).toHaveBeenCalledTimes(1);
    expect(hook.result.current.leaving).toBeNull();
  });

  it("asks where it cannot save, and stays or goes as the person says", async () => {
    const { hook, port } = await failing();
    (port.getPage as ReturnType<typeof vi.fn>).mockRejectedValue(refusal(0));
    const go = vi.fn();
    await act(() => hook.result.current.leave(go));
    expect(go).not.toHaveBeenCalled();
    act(() => hook.result.current.leaving?.stay());
    expect(hook.result.current.leaving).toBeNull();
    await act(() => hook.result.current.leave(go));
    act(() => hook.result.current.leaving?.go());
    expect(go).toHaveBeenCalledTimes(1);
  });

  it("asks where the server does not answer", async () => {
    const { port, hold } = portFor();
    const { result } = await open(port);
    vi.useFakeTimers();
    try {
      hold();
      act(() => result.current.setTitle("Mine"));
      const go = vi.fn();
      await act(async () => {
        const left = result.current.leave(go);
        await vi.runAllTimersAsync();
        await left;
      });
      expect(go).not.toHaveBeenCalled();
      expect(result.current.leaving).not.toBeNull();
    } finally {
      vi.useRealTimers();
    }
  });

  // A write that takes longer than leaving waits for, and the question
  // that comes of it.
  const slow = async () => {
    const all = portFor([first, makePage("q")]);
    const { result, rerender } = await open(all.port);
    const go = vi.fn();
    vi.useFakeTimers();
    try {
      all.hold();
      act(() => result.current.setTitle("Mine"));
      await act(async () => {
        const left = result.current.leave(go);
        await vi.runAllTimersAsync();
        await left;
      });
    } finally {
      vi.useRealTimers();
    }
    expect(result.current.leaving).not.toBeNull();
    return { ...all, result, rerender, go };
  };

  it("goes by itself once a slow write is kept, and does not ask again", async () => {
    const { result, go, release, server } = await slow();
    await act(async () => release());
    await waitFor(() => expect(result.current.save).toBe("saved"));
    expect(server.get("p")?.title).toBe("Mine");
    expect(go).toHaveBeenCalledTimes(1);
    expect(result.current.leaving).toBeNull();
    act(() => result.current.setTitle("Mine too"));
    expect(result.current.leaving).toBeNull();
    await waitFor(() => expect(server.get("p")?.title).toBe("Mine too"));
    expect(go).toHaveBeenCalledTimes(1);
  });

  it("stays where the person went on writing before a slow write was kept", async () => {
    const { result, go, release, server } = await slow();
    act(() => result.current.setTitle("Mine too"));
    expect(result.current.leaving).toBeNull();
    await act(async () => release());
    await waitFor(() => expect(server.get("p")?.title).toBe("Mine too"));
    await waitFor(() => expect(result.current.save).toBe("saved"));
    expect(go).not.toHaveBeenCalled();
    expect(result.current.leaving).toBeNull();
  });

  it("stays where the person said so, even once a slow write is kept", async () => {
    const { result, go, release } = await slow();
    act(() => result.current.leaving?.stay());
    await act(async () => release());
    await waitFor(() => expect(result.current.save).toBe("saved"));
    expect(go).not.toHaveBeenCalled();
  });

  it("does not ask again on coming back to a page left another way", async () => {
    const { result, rerender, go, release } = await slow();
    rerender({ id: "q" });
    await act(async () => release());
    await waitFor(() => expect(result.current.page?.id).toBe("q"));
    rerender({ id: "p" });
    await waitFor(() => expect(result.current.page?.id).toBe("p"));
    expect(result.current.leaving).toBeNull();
    expect(go).not.toHaveBeenCalled();
  });

  it("holds the edit when the page is left all the same, and brings it back over what others wrote", async () => {
    const { hook, port, server, theirs } = await failing();
    const read = (
      port.getPage as ReturnType<typeof vi.fn>
    ).getMockImplementation()!;
    // The try made on the way out does not get through either.
    (port.getPage as ReturnType<typeof vi.fn>).mockRejectedValueOnce(
      refusal(0),
    );
    hook.rerender({ id: "q" });
    await act(async () => {});
    (port.getPage as ReturnType<typeof vi.fn>).mockImplementation(read);
    await waitFor(() => expect(server.get("p")?.title).toBe("First"));
    theirs({ blocks: [line("t", "theirs")] });

    hook.rerender({ id: "p" });
    await waitFor(() => expect(hook.result.current.page?.title).toBe("Mine"));
    expect(hook.result.current.page?.blocks[0].text).toBe("theirs");
    await waitFor(() => expect(server.get("p")?.title).toBe("Mine"));
    expect(server.get("p")?.blocks[0].text).toBe("theirs");
  });

  it("warns before the window closes over it, and not otherwise", async () => {
    const close = () => {
      const e = new Event("beforeunload", { cancelable: true });
      window.dispatchEvent(e);
      return e.defaultPrevented;
    };
    const { hook } = await failing();
    expect(close()).toBe(true);
    await act(() => hook.result.current.retry());
    await waitFor(() => expect(hook.result.current.save).toBe("saved"));
    expect(close()).toBe(false);
  });
});

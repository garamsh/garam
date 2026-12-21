import { act, renderHook, waitFor } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

import { makePage } from "../../../testing/cowork";
import type { Page } from "../../port/model";
import type { CoworkPort } from "../../port/port";
import { usePage } from "../use-page";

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
  const hook = renderHook(() => usePage(port, "p"));
  await waitFor(() => expect(hook.result.current.page).not.toBeNull());
  return hook;
};

describe("writing a page through the port", () => {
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

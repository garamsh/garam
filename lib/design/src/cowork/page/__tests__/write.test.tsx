import { act, renderHook, waitFor } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

import { makePage } from "../../../testing/cowork";
import type { Page } from "../../port/model";
import type { CoworkPort } from "../../port/port";
import { usePage } from "../use-page";

const first = makePage("p", { title: "First", version: 3 });

// A port that keeps what it is written and answers with the next
// version, as the server does; `hold` makes it wait for the test.
function portFor() {
  const held: (() => void)[] = [];
  let hold = false;
  let version = first.version;
  const changePage = vi.fn(
    async (id: string, change: { title?: string }, over: number) => {
      if (over !== version) throw new Error("stale");
      if (hold) await new Promise<void>((done) => held.push(done));
      version += 1;
      return {
        ...first,
        ...change,
        id,
        version,
        at: 42,
        by: "me",
      } as Page;
    },
  );
  const port = {
    getPage: vi.fn(async () => ({ ...first, version })),
    roleOn: vi.fn(async () => "edit"),
    listShares: vi.fn(async () => []),
    openLive: vi.fn(() => ({ close: vi.fn() })),
    changePage,
  } as unknown as CoworkPort;
  return {
    port,
    changePage,
    hold: () => {
      hold = true;
    },
    release: () => {
      hold = false;
      held.splice(0).forEach((done) => done());
    },
    stale: () => {
      version += 5;
    },
  };
}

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
    const { port, changePage, stale } = portFor();
    const { result } = await open(port);
    stale();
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

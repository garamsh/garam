import { act, renderHook } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { makePage } from "../../../testing/cowork";
import type { Block, Page } from "../../port/model";
import type { CoworkPort, PageCursor } from "../../port/port";
import { useTitle } from "../../collection/use-title";
import { typing } from "../save-rhythm";
import { stranded, usePage } from "../use-page";

const line = (id: string, text: string, more?: Partial<Block>): Block => ({
  id,
  type: "p",
  text,
  by: "me",
  ...more,
});
const first = makePage("p", {
  title: "First",
  version: 3,
  blocks: [line("a", "one"), line("t", "task", { type: "todo" })],
});
const words = (text: string) => [line("a", text), first.blocks[1]];

function server() {
  let now = structuredClone(first);
  let slow: Promise<void> | null = null;
  let cursors: (c: PageCursor[], body: string) => void = () => {};
  let lost: (error: Error) => void = () => {};
  let heard: (page: Page) => void = () => {};
  const changePage = vi.fn(async (_: string, change: Partial<Page>) => {
    await slow;
    now = { ...now, ...change, version: now.version + 1 };
    return structuredClone(now);
  });
  const port = {
    getPage: async () => structuredClone(now),
    roleOn: async () => "edit",
    listShares: async () => [],
    openLive: (
      _: string,
      onChange: (page: Page) => void,
      onLost: (error: Error) => void,
      onCursors: (c: PageCursor[], body: string) => void,
    ) => {
      lost = onLost;
      heard = onChange;
      cursors = onCursors;
      return { close: () => {} };
    },
    changePage,
  } as unknown as CoworkPort;
  return {
    port,
    changePage,
    text: () => now.blocks[0].text,
    lose: () => lost(new Error("lost")),
    wrote: (change: Partial<Page>) => {
      now = { ...now, ...change, version: now.version + 1 };
      heard(structuredClone(now));
    },
    someone: () => cursors([{ id: "o", name: "O", color: 0, at: 0 }], ""),
    stall: () => {
      let done = () => {};
      slow = new Promise<void>((resolve) => (done = resolve));
      return () => done();
    },
  };
}

const passed = (ms: number) => act(() => vi.advanceTimersByTimeAsync(ms));

async function open(at: ReturnType<typeof server>) {
  const hook = renderHook(() => usePage(at.port, "p"));
  await passed(0);
  expect(hook.result.current.page).not.toBeNull();
  return hook;
}

beforeEach(() => vi.useFakeTimers());
afterEach(() => {
  vi.useRealTimers();
  vi.restoreAllMocks();
});

describe("when what is typed is sent", () => {
  it("waits for the person to stop for a second, and sends it once", async () => {
    const at = server();
    const { result } = await open(at);
    for (const text of ["one t", "one tw", "one two"]) {
      act(() => result.current.setBlocks(words(text)));
      await passed(900);
    }
    expect(at.changePage).not.toHaveBeenCalled();
    await passed(100);
    expect(at.changePage).toHaveBeenCalledTimes(1);
    expect(at.text()).toBe("one two");
    expect(result.current.save).toBe("saved");
  });

  it("sends every five seconds where the person does not stop", async () => {
    const at = server();
    const { result } = await open(at);
    for (let i = 1; i <= 24; i++) {
      act(() => result.current.setBlocks(words("x".repeat(i))));
      await passed(500);
    }
    expect(at.changePage).toHaveBeenCalledTimes(2);
  });

  it("sends a box ticked at once, with what was typed before it", async () => {
    const at = server();
    const { result } = await open(at);
    act(() => result.current.setBlocks(words("typed")));
    expect(at.changePage).not.toHaveBeenCalled();
    act(() =>
      result.current.setBlocks([
        line("a", "typed"),
        { ...first.blocks[1], checked: true },
      ]),
    );
    await passed(0);
    expect(at.changePage).toHaveBeenCalledTimes(1);
    expect(at.text()).toBe("typed");
  });

  it.each([
    [
      "the tab is hidden",
      () => {
        vi.spyOn(document, "visibilityState", "get").mockReturnValue("hidden");
        document.dispatchEvent(new Event("visibilitychange"));
      },
    ],
    ["the window is left", () => dispatchEvent(new Event("blur"))],
    ["the window goes", () => dispatchEvent(new Event("pagehide"))],
    ["the tab is closed", () => dispatchEvent(new Event("beforeunload"))],
    [
      "the person saves",
      () =>
        dispatchEvent(
          new KeyboardEvent("keydown", { key: "s", ctrlKey: true }),
        ),
    ],
  ])("sends at once as %s", async (_, happens) => {
    const at = server();
    const { result } = await open(at);
    act(() => result.current.setBlocks(words("typed")));
    act(() => void happens());
    await passed(0);
    expect(at.text()).toBe("typed");
  });

  it("sends as the page is left", async () => {
    const at = server();
    const { result, unmount } = await open(at);
    act(() => result.current.setBlocks(words("typed")));
    unmount();
    await passed(0);
    expect(at.text()).toBe("typed");
  });

  const composed = (on: "start" | "end") =>
    act(() => {
      document.dispatchEvent(new Event(`composition${on}`, { bubbles: true }));
    });

  it("waits out a character being composed, to the cap only", async () => {
    const at = server();
    const { result } = await open(at);
    act(() => result.current.setBlocks(words("가")));
    composed("start");
    await passed(4999);
    expect(at.changePage).not.toHaveBeenCalled();
    // What is finished goes; the character being composed is in no line.
    await passed(1);
    expect(at.text()).toBe("가");
    composed("end");
    await passed(6000);
    expect(at.changePage).toHaveBeenCalledTimes(1);
  });

  it("sends what waits the pause out as the character ends", async () => {
    const at = server();
    const { result } = await open(at);
    act(() => result.current.setBlocks(words("가")));
    composed("start");
    await passed(2000);
    expect(at.changePage).not.toHaveBeenCalled();
    composed("end");
    await passed(0);
    expect(at.text()).toBe("가");
  });

  it("waits less where someone else is in the page", async () => {
    const at = server();
    const { result } = await open(at);
    act(() => at.someone());
    act(() => result.current.setBlocks(words("typed")));
    await passed(300);
    expect(at.text()).toBe("typed");
  });

  it("waits again for what is typed once the urgent has gone", async () => {
    const at = server();
    const { result } = await open(at);
    const answer = at.stall();
    act(() => result.current.setBlocks(words("typed")));
    await passed(1000);
    // Ticked while the write is out, so it follows the answer at once.
    act(() =>
      result.current.setBlocks([
        line("a", "typed"),
        { ...first.blocks[1], checked: true },
      ]),
    );
    await act(async () => answer());
    await passed(0);
    expect(at.changePage).toHaveBeenCalledTimes(2);
    const again = at.stall();
    act(() =>
      result.current.setBlocks([
        line("a", "typed on"),
        { ...first.blocks[1], checked: true },
      ]),
    );
    await act(async () => again());
    await passed(500);
    expect(at.changePage).toHaveBeenCalledTimes(2);
    await passed(500);
    expect(at.changePage).toHaveBeenCalledTimes(3);
  });

  it("sends what is typed while a write is out in one that follows", async () => {
    const at = server();
    const { result } = await open(at);
    const answer = at.stall();
    act(() => result.current.setBlocks(words("one")));
    await passed(1000);
    act(() => result.current.setBlocks(words("one two")));
    await passed(1000);
    expect(at.changePage).toHaveBeenCalledTimes(1);
    await act(async () => answer());
    await passed(0);
    expect(at.changePage).toHaveBeenCalledTimes(2);
    expect(at.text()).toBe("one two");
    expect(result.current.page?.blocks[0].text).toBe("one two");
    expect(result.current.save).toBe("saved");
  });

  it("takes in what another wrote while typing waits", async () => {
    const at = server();
    const { result } = await open(at);
    act(() => result.current.setBlocks(words("typed")));
    act(() => at.wrote({ title: "Theirs" }));
    expect(result.current.page?.title).toBe("Theirs");
    expect(result.current.page?.blocks[0].text).toBe("typed");
    await passed(1000);
    // Sent over their version, so nothing refuses it.
    expect(at.changePage).toHaveBeenCalledWith("p", expect.anything(), 4);
  });

  it("takes it in once the character being composed ends", async () => {
    const at = server();
    const { result } = await open(at);
    act(() => result.current.setBlocks(words("typed")));
    composed("start");
    act(() => at.wrote({ title: "Theirs" }));
    expect(result.current.page?.title).toBe("First");
    composed("end");
    expect(result.current.page?.title).toBe("Theirs");
  });

  it("runs a write of the app's own after what was just typed", async () => {
    const at = server();
    const { result } = await open(at);
    act(() => result.current.setBlocks(words("typed")));
    const seen: string[] = [];
    await act(() =>
      result.current.afterSaves(async () => {
        seen.push(at.text()!);
        return at.port.getPage("p");
      }),
    );
    expect(seen).toEqual(["typed"]);
  });

  it.each([
    ["the save keys", { ctrlKey: true, key: "s" }],
    [
      "the save keys of a Korean layout",
      { metaKey: true, key: "ㄴ", code: "KeyS" },
    ],
  ])("sends on %s", async (_, keys) => {
    const at = server();
    const { result } = await open(at);
    act(() => result.current.setBlocks(words("typed")));
    const press = new KeyboardEvent("keydown", { ...keys, cancelable: true });
    act(() => void dispatchEvent(press));
    await passed(0);
    expect(at.text()).toBe("typed");
    expect(press.defaultPrevented).toBe(true);
  });

  it("sends once the focus leaves the lines, not between them", async () => {
    const at = server();
    const { result } = await open(at);
    const [one, two] = [0, 1].map(() => {
      const made = document.createElement("div");
      made.setAttribute("contenteditable", "true");
      made.tabIndex = 0;
      return document.body.appendChild(made);
    });
    const menu = document.body.appendChild(document.createElement("button"));
    act(() => one.focus());
    act(() => result.current.setBlocks(words("typed")));
    act(() => two.focus());
    await passed(0);
    expect(at.changePage).not.toHaveBeenCalled();
    act(() => menu.focus());
    await passed(0);
    expect(at.text()).toBe("typed");
    for (const made of [one, two, menu]) made.remove();
  });

  it("says it is saving only of a write that takes long", async () => {
    const at = server();
    const { result } = await open(at);
    const answer = at.stall();
    act(() => result.current.setBlocks(words("typed")));
    await passed(1000);
    expect(at.changePage).toHaveBeenCalledTimes(1);
    await passed(1900);
    expect(result.current.save).toBe("waiting");
    await passed(100);
    expect(result.current.save).toBe("saving");
    await act(async () => answer());
    expect(result.current.save).toBe("saved");
  });

  it("keeps for copying what waited where the page is lost", async () => {
    const at = server();
    const { result } = await open(at);
    act(() => result.current.setBlocks(words("typed")));
    act(() => at.lose());
    await passed(6000);
    expect(at.changePage).not.toHaveBeenCalled();
    expect(stranded(at.port)[0].blocks[0].text).toBe("typed");
  });
});

describe("a title written among others", () => {
  it("is kept after a second's pause, and every five without one", async () => {
    const setTitle = vi.fn();
    const { result } = renderHook(() => useTitle(first, setTitle));
    act(() => result.current.write("A"));
    await passed(1000);
    expect(setTitle).toHaveBeenCalledTimes(1);
    for (let i = 0; i < 12; i++) {
      act(() => result.current.write("B".repeat(i + 1)));
      await passed(500);
    }
    expect(setTitle).toHaveBeenCalledTimes(2);
  });

  it.each(["pagehide", "hidden"])("is kept on %s", async (leaving) => {
    const setTitle = vi.fn();
    const { result } = renderHook(() => useTitle(first, setTitle));
    act(() => result.current.write("A"));
    if (leaving === "hidden") {
      vi.spyOn(document, "visibilityState", "get").mockReturnValue("hidden");
      act(() => void document.dispatchEvent(new Event("visibilitychange")));
    } else act(() => void dispatchEvent(new Event("pagehide")));
    expect(setTitle).toHaveBeenCalledWith("p", "A");
  });
});

describe("what counts as typing", () => {
  const page = first;
  it.each([
    ["words in a line", { blocks: words("other") }, true],
    ["the title", { title: "Other" }, true],
    ["a line broken", { blocks: [...first.blocks, line("n", "")] }, true],
    ["a line taken away by typing", { blocks: [first.blocks[0]] }, true],
    [
      "a box ticked",
      { blocks: [first.blocks[0], { ...first.blocks[1], checked: true }] },
      false,
    ],
    [
      "lines put in at once, as a template is",
      { blocks: [...first.blocks, line("m", "x"), line("n", "y")] },
      false,
    ],
    ["lines moved", { blocks: [first.blocks[1], first.blocks[0]] }, false],
    [
      "a line turned into another kind",
      { blocks: [line("a", "one", { type: "h1" }), first.blocks[1]] },
      false,
    ],
    [
      "a bot asked",
      { blocks: [...first.blocks, line("b", "", { type: "bot" })] },
      false,
    ],
  ])("%s", (_, change, is) => {
    expect(typing(page, change)).toBe(is);
  });
});

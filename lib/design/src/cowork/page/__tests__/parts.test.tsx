import {
  cleanup,
  fireEvent,
  render,
  act,
  renderHook,
  screen,
  waitFor,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";

import { Dialog, DialogContent, DialogTitle } from "../../../ui/dialog";
import {
  env,
  expectTouchSized,
  makePage,
  mount,
} from "../../../testing/cowork";
import type { Block } from "../../port/model";
import type { CoworkPort } from "../../port/port";
import { CoworkProvider } from "../../env/env";
import { Boundary } from "../boundary";
import { LeaveDialog } from "../leave-dialog";
import { MarkdownView } from "../markdown-view";
import { keyLabel, MORE_LIMIT, moreItems } from "../more";
import { ScrollRow } from "../scroll-row";
import { Shut } from "../shut";
import { Templates } from "../templates";
import { usePage } from "../use-page";

const t = (w: string) => w;

describe("the entries of the ⋯", () => {
  const run = {
    wide: { on: false, toggle: vi.fn() },
    history: vi.fn(),
    saveTemplate: vi.fn(),
  };
  const pin = { id: "pin", label: "pin", key: "p", run: vi.fn() };
  const ask = { id: "ask", label: "ask", key: "a", run: vi.fn() };

  it("puts the favourite first, however the app lists what it adds", () => {
    expect(moreItems(t, false, run, [ask, pin]).map((m) => m.id)).toEqual([
      "pin",
      "wide",
      "history",
      "template",
      "ask",
    ]);
  });

  it("stays within five entries with the trash beside them", () => {
    expect(moreItems(t, false, run, [pin]).length + 1).toBe(MORE_LIMIT);
  });

  it("drops what writes for a reader, and the history where there is none", () => {
    expect(moreItems(t, true, run).map((m) => m.id)).toEqual([
      "wide",
      "history",
    ]);
    expect(
      moreItems(t, false, { ...run, history: undefined }).map((m) => m.id),
    ).toEqual(["wide", "template"]);
  });

  it("writes a key as Ctrl Alt and its letter", () => {
    expect(keyLabel("h")).toBe("Ctrl Alt H");
  });
});

describe("a screen's fault", () => {
  function Bomb({ on }: { on: boolean }) {
    if (on) throw new Error("it broke");
    return <p>fine</p>;
  }

  it("stays on that screen, shows what broke and loads again when asked", async () => {
    vi.spyOn(console, "error").mockImplementation(() => {});
    let on = true;
    const { rerender } = mount(
      <Boundary at="one">
        <Bomb on={on} />
      </Boundary>,
    );
    expect(screen.getByRole("alert")).toHaveTextContent("fault.said");
    expect(screen.getByRole("alert")).toHaveTextContent("it broke");
    on = false;
    rerender(
      <CoworkProvider env={env}>
        <Boundary at="one">
          <Bomb on={on} />
        </Boundary>
      </CoworkProvider>,
    );
    await userEvent.click(screen.getByRole("button", { name: "fault.again" }));
    expect(screen.getByText("fine")).toBeVisible();
    vi.restoreAllMocks();
  });

  it("clears the fault when the person goes elsewhere", () => {
    vi.spyOn(console, "error").mockImplementation(() => {});
    const { rerender } = mount(
      <Boundary at="one">
        <Bomb on />
      </Boundary>,
    );
    expect(screen.getByRole("alert")).toBeVisible();
    rerender(
      <CoworkProvider env={env}>
        <Boundary at="two">
          <Bomb on={false} />
        </Boundary>
      </CoworkProvider>,
    );
    expect(screen.queryByRole("alert")).toBeNull();
    vi.restoreAllMocks();
  });

  it("gives the retry 44px with a finger", () => {
    vi.spyOn(console, "error").mockImplementation(() => {});
    mount(
      <Boundary at="one">
        <Bomb on />
      </Boundary>,
    );
    expectTouchSized(document.body);
    vi.restoreAllMocks();
  });
});

describe("a row wider than the page", () => {
  it("shows no button where all of it is in sight", () => {
    mount(<ScrollRow>wide</ScrollRow>);
    expect(screen.queryByRole("button")).toBeNull();
  });

  it("shows a button on the edge that has more, and scrolls on when pressed", async () => {
    let row: HTMLElement | undefined;
    const proto = HTMLElement.prototype;
    const clientWidth = Object.getOwnPropertyDescriptor(proto, "clientWidth");
    const scrollWidth = Object.getOwnPropertyDescriptor(proto, "scrollWidth");
    Object.defineProperty(proto, "clientWidth", {
      configurable: true,
      value: 100,
    });
    Object.defineProperty(proto, "scrollWidth", {
      configurable: true,
      value: 300,
    });
    try {
      const { container } = mount(<ScrollRow>wide</ScrollRow>);
      row = container.querySelector<HTMLElement>(".overflow-x-auto")!;
      row.scrollBy = vi.fn() as never;
      act(() => {
        row!.dispatchEvent(new Event("scroll"));
      });
      expect(screen.queryByRole("button", { name: "scroll.back" })).toBeNull();
      await userEvent.click(
        screen.getByRole("button", { name: "scroll.more" }),
      );
      expect(row.scrollBy).toHaveBeenCalledWith({
        left: 80,
        behavior: "smooth",
      });
      expectTouchSized(document.body);
    } finally {
      if (clientWidth) Object.defineProperty(proto, "clientWidth", clientWidth);
      else Reflect.deleteProperty(proto, "clientWidth");
      if (scrollWidth) Object.defineProperty(proto, "scrollWidth", scrollWidth);
      else Reflect.deleteProperty(proto, "scrollWidth");
    }
  });
});

describe("the ✕ of a window", () => {
  it("is named in the screen's language and closes the dialog", async () => {
    const onOpenChange = vi.fn();
    mount(
      <Dialog open onOpenChange={onOpenChange}>
        <DialogContent showCloseButton={false}>
          <DialogTitle>x</DialogTitle>
          <Shut />
        </DialogContent>
      </Dialog>,
    );
    await userEvent.click(screen.getByRole("button", { name: "close" }));
    expect(onOpenChange).toHaveBeenCalledWith(false);
  });
});

describe("the page as Markdown", () => {
  const blocks: Block[] = [
    { id: "1", type: "h1" as const, text: "Title", by: "me" },
    { id: "2", type: "p" as const, text: "Some <b>bold</b>", by: "me" },
  ];

  function view(readOnly: boolean) {
    const apply = vi.fn();
    const close = vi.fn();
    mount(
      <MarkdownView
        blocks={blocks}
        titleOf={(id) => id}
        open
        close={close}
        readOnly={readOnly}
        apply={apply}
      />,
    );
    return { apply, close };
  }

  it("shows the lines as the text the server keeps", () => {
    view(false);
    expect(document.querySelector('[data-slot="dialog-overlay"]')).toHaveClass(
      "flat-shade",
    );
    expect(screen.getByRole("textbox", { name: "asMarkdown" })).toHaveValue(
      "# Title\nSome **bold**",
    );
  });

  it("writes the text back into lines where it is changed and applied", async () => {
    const { apply, close } = view(false);
    const field = screen.getByRole("textbox", { name: "asMarkdown" });
    await userEvent.clear(field);
    await userEvent.type(field, "## Two");
    await userEvent.click(
      screen.getByRole("button", { name: "applyMarkdown" }),
    );
    expect(apply).toHaveBeenCalledWith([
      expect.objectContaining({ type: "h2", text: "Two", by: "me" }),
    ]);
    expect(close).toHaveBeenCalled();
  });

  it("writes nothing where it is applied unchanged", async () => {
    const { apply, close } = view(false);
    await userEvent.click(
      screen.getByRole("button", { name: "applyMarkdown" }),
    );
    expect(apply).not.toHaveBeenCalled();
    expect(close).toHaveBeenCalled();
  });

  it("changes the one line, and leaves those others wrote behind the window", async () => {
    const apply = vi.fn();
    const draw = (lines: Block[]) => (
      <CoworkProvider env={env}>
        <MarkdownView
          blocks={lines}
          titleOf={(id) => id}
          open
          close={() => {}}
          readOnly={false}
          apply={apply}
        />
      </CoworkProvider>
    );
    const { rerender } = render(draw(blocks));
    const later: Block = { id: "3", type: "p", text: "theirs", by: "minji" };
    rerender(draw([...blocks, later]));
    fireEvent.change(screen.getByRole("textbox", { name: "asMarkdown" }), {
      target: { value: "# Titles\nSome **bold**" },
    });
    await userEvent.click(
      screen.getByRole("button", { name: "applyMarkdown" }),
    );
    expect(apply).toHaveBeenCalledWith([
      expect.objectContaining({ id: "1", type: "h1", text: "Titles" }),
      blocks[1],
      later,
    ]);
  });

  it("is read and not applied by a reader", () => {
    view(true);
    expect(screen.getByRole("textbox", { name: "asMarkdown" })).toHaveAttribute(
      "readonly",
    );
    expect(screen.queryByRole("button", { name: "applyMarkdown" })).toBeNull();
  });
});

describe("leaving with an edit that is not kept", () => {
  it("asks, and stays or goes as the person says", async () => {
    const leaving = { stay: vi.fn(), go: vi.fn() };
    mount(<LeaveDialog leaving={leaving} />);
    expect(document.querySelector('[data-slot="dialog-overlay"]')).toHaveClass(
      "flat-shade",
    );
    await userEvent.click(screen.getByRole("button", { name: "leave.stay" }));
    expect(leaving.stay).toHaveBeenCalledTimes(1);
    await userEvent.click(screen.getByRole("button", { name: "leave.go" }));
    expect(leaving.go).toHaveBeenCalledTimes(1);
    expectTouchSized(document.body);
  });

  it("asks nothing where there is nothing to lose", () => {
    mount(<LeaveDialog leaving={null} />);
    expect(screen.queryByRole("dialog")).toBeNull();
  });
});

describe("an empty page's starting points", () => {
  const templates = ["a", "b", "c", "d", "e"].map((id) => ({
    id,
    name: `Template ${id}`,
  }));

  const mine = (own: typeof templates, apply = vi.fn()) =>
    mount(<Templates own={own} builtins={[]} apply={apply} />);

  it("shows at most four, and the rest behind one line", async () => {
    const apply = vi.fn();
    mine(templates, apply);
    expect(screen.queryByRole("button", { name: "Template e" })).toBeNull();
    await userEvent.click(screen.getByRole("button", { name: "allTemplates" }));
    await userEvent.click(screen.getByRole("button", { name: "Template e" }));
    expect(apply).toHaveBeenCalledWith("e");
    expect(screen.queryByRole("button", { name: "allTemplates" })).toBeNull();
  });

  it("says who reads a template under its name", () => {
    mount(
      <Templates
        own={[{ id: "a", name: "Notes", about: "Sales" }]}
        builtins={[]}
        apply={() => {}}
      />,
    );
    expect(
      screen.getByRole("button", { name: "Notes" }),
    ).toHaveAccessibleDescription("Sales");
  });

  it("names a section only where it holds any", () => {
    mine(templates);
    expect(screen.getByText("ownTemplates")).toBeDefined();
    expect(screen.queryByText("builtinTemplates")).toBeNull();
    cleanup();
    mine([]);
    expect(screen.queryByText("ownTemplates")).toBeNull();
  });

  it("gives every press 44px with a finger", () => {
    mine(templates);
    expectTouchSized(document.body);
  });
});

describe("a page read through the port", () => {
  const first = makePage("p", { title: "First" });
  const portFor = (over: Partial<CoworkPort> = {}) => {
    const live: { push: (p: ReturnType<typeof makePage>) => void } = {
      push: () => {},
    };
    const close = vi.fn();
    const port = {
      getPage: vi.fn(async () => first),
      roleOn: vi.fn(async () => "edit" as const),
      listShares: vi.fn(async () => [{ who: "minji", role: "view" as const }]),
      setShares: vi.fn(async () => {}),
      openLive: vi.fn((_id: string, onChange: typeof live.push) => {
        live.push = onChange;
        return { close };
      }),
      ...over,
    } as unknown as CoworkPort;
    return { port, live, close };
  };

  it("loads the page, the role and the grants, and follows what is written", async () => {
    const { port, live } = portFor();
    const { result } = renderHook(() => usePage(port, "p"));
    await waitFor(() => expect(result.current.page).toEqual(first));
    expect(result.current.role).toBe("edit");
    expect(result.current.shares).toEqual([{ who: "minji", role: "view" }]);
    act(() => live.push({ ...first, title: "Second" }));
    expect(result.current.page?.title).toBe("Second");
  });

  it("ends the watch when the screen goes", async () => {
    const { port, close } = portFor();
    const { result, unmount } = renderHook(() => usePage(port, "p"));
    await waitFor(() => expect(result.current.page).not.toBeNull());
    unmount();
    expect(close).toHaveBeenCalledTimes(1);
  });

  it("holds a fault the port answers with, and no page", async () => {
    const { port } = portFor({
      getPage: vi.fn(async () => {
        throw new Error("gone");
      }),
    });
    const { result } = renderHook(() => usePage(port, "p"));
    await waitFor(() => expect(result.current.fault?.message).toBe("gone"));
    expect(result.current.page).toBeNull();
  });

  it("keeps the grants through the port, and shows what the server holds where it refuses", async () => {
    const { port } = portFor({
      setShares: vi.fn(async () => {
        throw new Error("refused");
      }),
    });
    const { result } = renderHook(() => usePage(port, "p"));
    await waitFor(() => expect(result.current.shares).toHaveLength(1));
    await act(async () => {
      await expect(
        result.current.share([{ who: "loa", role: "edit" }]),
      ).rejects.toThrow("refused");
    });
    expect(port.setShares).toHaveBeenCalledWith(
      "p",
      [{ who: "loa", role: "edit" }],
      undefined,
    );
    expect(result.current.shares).toEqual([{ who: "minji", role: "view" }]);
  });

  it("opens the page where the grants cannot be read, and writes none until they are", async () => {
    let reads = 0;
    const { port } = portFor({
      listShares: vi.fn(async () => {
        if (!reads++) throw new Error("unreachable");
        return [{ who: "minji", role: "view" as const }];
      }),
    });
    const { result } = renderHook(() => usePage(port, "p"));
    await waitFor(() => expect(result.current.page).toEqual(first));
    expect(result.current.fault).toBeNull();
    expect(result.current.sharesUnread).toBe(true);
    await act(async () => {
      await expect(result.current.share([])).rejects.toThrow();
    });
    expect(port.setShares).not.toHaveBeenCalled();
    await act(() => result.current.readShares());
    expect(result.current.sharesUnread).toBe(false);
    expect(result.current.shares).toEqual([{ who: "minji", role: "view" }]);
  });

  it("shows the grants changed at once", async () => {
    const { port } = portFor();
    const { result } = renderHook(() => usePage(port, "p"));
    await waitFor(() => expect(result.current.shares).toHaveLength(1));
    await act(async () => {
      await result.current.share([]);
    });
    expect(result.current.shares).toEqual([]);
    expect(port.setShares).toHaveBeenCalledWith("p", [], undefined);
  });
});

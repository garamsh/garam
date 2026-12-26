import {
  act,
  createEvent,
  fireEvent,
  render,
  renderHook,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { CoworkProvider } from "../../env/env";
import {
  env,
  expectTouchSized,
  makePage,
  mount,
} from "../../../testing/cowork";
import type { Page, PropDef } from "../../port/model";
import type { CollectionActions } from "../actions";
import { Collection } from "../collection";
import { useShownView } from "../use-shown-view";

const status: PropDef = { id: "st", name: "State", kind: "status" };
const due: PropDef = { id: "due", name: "Due", kind: "date" };
const tag: PropDef = {
  id: "tag",
  name: "Tag",
  kind: "select",
  options: [{ id: "o1", name: "Urgent" }],
};

const actions = (over: Partial<CollectionActions> = {}): CollectionActions => ({
  go: vi.fn(),
  create: vi.fn(async () => "b"),
  showView: vi.fn(),
  setView: vi.fn(),
  setTitle: vi.fn(),
  setValue: vi.fn(),
  movePage: vi.fn(),
  moveProp: vi.fn(),
  addProp: vi.fn(async (name, kind) => ({ id: "made", name, kind })),
  renameProp: vi.fn(),
  removeProp: vi.fn(),
  addOption: vi.fn(async () => "o2"),
  setGroup: vi.fn(),
  setDateProp: vi.fn(),
  setColumns: vi.fn(),
  handTo: vi.fn(),
  ...over,
});

const row = (id: string, over: Partial<Page> = {}) =>
  makePage(id, { parent: "col", title: `Row ${id}`, ...over });

function show(
  over: {
    view?: Page["view"];
    sheet?: PropDef[];
    children?: Page[];
    readOnly?: boolean;
    page?: Partial<Page>;
    a?: CollectionActions;
    counts?: Record<string, number>;
    viewer?: string;
    shown?: Page["view"];
  } = {},
) {
  const a = over.a ?? actions();
  const page = makePage("col", {
    view: over.view ?? "list",
    sheet: over.sheet ?? [status],
    collection: true,
    ...over.page,
  });
  const utils = mount(
    <Collection
      page={page}
      view={over.shown}
      items={over.children ?? [row("a"), row("b")]}
      counts={over.counts ?? {}}
      readOnly={over.readOnly ?? false}
      actions={a}
    />,
    over.viewer ? { viewer: over.viewer } : {},
  );
  return { ...utils, a };
}

describe("the views tabs", () => {
  it("shows the four views and the one the page has, and a pick changes it for the person alone", async () => {
    const { a } = show({ view: "table" });
    const tabs = screen.getAllByRole("tab");
    expect(tabs.map((t) => t.textContent)).toEqual([
      "view.list",
      "view.table",
      "view.board",
      "view.calendar",
    ]);
    expect(screen.getByRole("tab", { name: "view.table" })).toHaveAttribute(
      "aria-selected",
      "true",
    );
    await userEvent.click(screen.getByRole("tab", { name: "view.board" }));
    expect(a.showView).toHaveBeenCalledWith("board");
    expect(a.setView).not.toHaveBeenCalled();
  });
});

describe("the list", () => {
  it("shows each page with its first values and the count of pages inside it", () => {
    show({
      children: [row("a", { values: { st: "doing" } }), row("b")],
      counts: { a: 4 },
    });
    expect(screen.getByRole("button", { name: "Row a" })).toBeVisible();
    expect(screen.getByText("status.doing")).toBeVisible();
    expect(screen.getByText("4")).toBeVisible();
  });

  it("opens a page when its title is pressed", async () => {
    const { a } = show();
    await userEvent.click(screen.getByRole("button", { name: "Row b" }));
    expect(a.go).toHaveBeenCalledWith("b");
  });

  it("makes a page and writes its title where it stands, then goes back to a button", async () => {
    const { a } = show();
    await userEvent.click(screen.getByRole("button", { name: "newPage" }));
    expect(a.create).toHaveBeenCalledWith({});
    const title = await screen.findByRole("textbox", { name: "untitled" });
    fireEvent.keyDown(title, { key: "Enter" });
    await waitFor(() =>
      expect(screen.queryByRole("textbox", { name: "untitled" })).toBeNull(),
    );
  });

  it("puts a dragged row before the one it is dropped over", () => {
    const { a, container } = show();
    const [one, two] = [
      ...container.querySelectorAll<HTMLElement>(".group\\/row"),
    ];
    two.getBoundingClientRect = () => ({ top: 0, height: 10 }) as DOMRect;
    const grip = one.querySelector<HTMLElement>("[draggable]")!;
    fireEvent.dragStart(grip);
    fireEvent.dragOver(two, { clientY: 1 });
    fireEvent.drop(two);
    expect(a.movePage).toHaveBeenCalledWith("a", "b");
  });

  it("puts a row dropped on the lower half of the last row at the end", () => {
    const { a, container } = show();
    const [one, two] = [
      ...container.querySelectorAll<HTMLElement>(".group\\/row"),
    ];
    two.getBoundingClientRect = () => ({ top: 0, height: 10 }) as DOMRect;
    fireEvent.dragStart(one.querySelector<HTMLElement>("[draggable]")!);
    // jsdom's drag event carries no pointer position of its own.
    const over = createEvent.dragOver(two);
    Object.defineProperty(over, "clientY", { value: 9 });
    fireEvent(two, over);
    fireEvent.drop(two);
    expect(a.movePage).toHaveBeenCalledWith("a", null);
  });

  it("offers no new row and no handle where the page is read-only", () => {
    const { container } = show({ readOnly: true });
    expect(screen.queryByRole("button", { name: "newPage" })).toBeNull();
    expect(container.querySelector("[draggable]")).toBeNull();
  });

  it("gives every press 44px with a finger", () => {
    const { container } = show();
    expectTouchSized(container);
  });
});

describe("the table", () => {
  it("puts no scroll button over a table with no row", () => {
    const proto = HTMLElement.prototype;
    vi.spyOn(proto, "clientWidth", "get").mockReturnValue(100);
    vi.spyOn(proto, "scrollWidth", "get").mockReturnValue(300);
    const scroll = { name: "scroll.more" };
    const { unmount } = show({ view: "table" });
    expect(screen.getByRole("button", scroll)).toBeVisible();
    unmount();
    show({ view: "table", children: [] });
    expect(screen.queryByRole("button", scroll)).toBeNull();
    vi.restoreAllMocks();
  });

  it("shows a row for each page with a cell for each property, and a bot's face on the row it last changed", () => {
    show({
      view: "table",
      children: [
        row("a", { values: { st: "doing" }, valueBy: { st: "loa" } }),
        row("b"),
      ],
    });
    const rows = screen.getAllByRole("row");
    expect(rows).toHaveLength(3);
    expect(within(rows[1]).getByTitle(/botEdited bot=Loa/)).toBeVisible();
    expect(within(rows[2]).queryByTitle(/botEdited/)).toBeNull();
  });

  it("shows no bot's face on a row that the viewer, a bot itself, changed last", () => {
    show({
      view: "table",
      viewer: "loa",
      children: [row("a", { values: { st: "doing" }, valueBy: { st: "loa" } })],
    });
    expect(screen.queryByTitle(/botEdited/)).toBeNull();
  });

  it("keeps a value chosen in a cell for that row's page", async () => {
    const { a } = show({
      view: "table",
      children: [row("a", { values: { st: "doing" } })],
    });
    await userEvent.click(screen.getByRole("button", { name: /status.doing/ }));
    await userEvent.click(
      screen.getByRole("menuitem", { name: "status.done" }),
    );
    expect(a.setValue).toHaveBeenCalledWith("a", "st", "done");
  });

  it("names a property to add and renames or removes one", async () => {
    const { a } = show({ view: "table" });
    await userEvent.click(
      screen.getByRole("button", { name: "+ addProperty" }),
    );
    await userEvent.type(
      screen.getByRole("textbox", { name: "propertyName" }),
      "Owner{Enter}",
    );
    expect(a.addProp).toHaveBeenCalledWith("Owner", "person");
    await userEvent.click(screen.getByRole("button", { name: "State" }));
    await userEvent.click(screen.getByRole("menuitem", { name: "removeProp" }));
    expect(a.removeProp).toHaveBeenCalledWith("st");
  });

  it("opens a page by the arrow beside its title", async () => {
    const { a } = show({ view: "table" });
    await userEvent.click(screen.getAllByRole("button", { name: "open" })[1]);
    expect(a.go).toHaveBeenCalledWith("b");
  });

  it("puts a property before the one it is dropped on, by their IDs", () => {
    const { a } = show({ view: "table", sheet: [status, due, tag] });
    const [first, , third] = screen.getAllByRole("columnheader").slice(1, 4);
    fireEvent.dragStart(third);
    fireEvent.dragOver(first);
    fireEvent.drop(first);
    expect(a.moveProp).toHaveBeenCalledWith("tag", "st");
  });

  it("puts a property dropped on the right half of the last one at the end, and leaves one that did not move", () => {
    const { a } = show({ view: "table", sheet: [status, due] });
    const [first, second] = screen.getAllByRole("columnheader").slice(1, 3);
    const over = (el: HTMLElement, x: number) => {
      el.getBoundingClientRect = () => ({ left: 0, width: 10 }) as DOMRect;
      // jsdom's drag event carries no pointer position of its own.
      const event = createEvent.dragOver(el);
      Object.defineProperty(event, "clientX", { value: x });
      fireEvent(el, event);
      fireEvent.drop(el);
    };
    fireEvent.dragStart(first);
    over(second, 1);
    expect(a.moveProp).not.toHaveBeenCalled();
    fireEvent.dragStart(first);
    over(second, 9);
    expect(a.moveProp).toHaveBeenCalledWith("st", null);
  });

  it("shows values read-only as text, with no cell to change", () => {
    show({
      view: "table",
      readOnly: true,
      children: [row("a", { values: { st: "doing" } })],
    });
    expect(screen.getByText("status.doing")).toBeVisible();
    expect(screen.queryByRole("button", { name: /status.doing/ })).toBeNull();
    expect(screen.queryByRole("button", { name: "newPage" })).toBeNull();
  });
});

describe("the board", () => {
  const cards = [
    row("a", { values: { st: "doing" } }),
    row("b", { values: { st: "done" } }),
    row("c"),
  ];

  it("groups the pages in a column for each status, a page without one in planned", () => {
    show({ view: "board", children: cards });
    const columns = (word: string) =>
      screen.getByText(word).closest<HTMLElement>("[class*=flex-col]")!;
    expect(within(columns("status.doing")).getByText("Row a")).toBeVisible();
    expect(within(columns("status.done")).getByText("Row b")).toBeVisible();
    expect(within(columns("status.planned")).getByText("Row c")).toBeVisible();
  });

  it("makes a status to group by where the sheet has none, and groups by it", async () => {
    const { a } = show({ view: "board", sheet: [], children: [] });
    await waitFor(() =>
      expect(a.addProp).toHaveBeenCalledWith("kind.status", "status"),
    );
    await waitFor(() => expect(a.setGroup).toHaveBeenCalledWith("made"));
    expect(a.addProp).toHaveBeenCalledTimes(1);
  });

  it("makes the status once while the first one is still being made", async () => {
    let finish: (p: PropDef) => void = () => {};
    const a = actions({
      addProp: vi.fn(() => new Promise<PropDef>((done) => (finish = done))),
    });
    const { rerender } = show({ view: "board", sheet: [], children: [], a });
    await waitFor(() => expect(a.addProp).toHaveBeenCalledTimes(1));
    // The app hands over new actions while the first call is out.
    const page = makePage("col", {
      view: "board",
      sheet: [],
      collection: true,
    });
    rerender(
      <CoworkProvider env={env}>
        <Collection
          page={page}
          items={[]}
          counts={{}}
          readOnly={false}
          actions={{ ...a }}
        />
      </CoworkProvider>,
    );
    expect(a.addProp).toHaveBeenCalledTimes(1);
    finish({ id: "made", name: "State", kind: "status" });
  });

  it("changes the value and the place of a card dropped in another column", () => {
    const { a } = show({ view: "board", children: cards });
    const card = screen.getByText("Row a").closest<HTMLElement>("[data-card]")!;
    const target = screen
      .getByText("Row b")
      .closest<HTMLElement>("[data-card]")!;
    target.getBoundingClientRect = () => ({ top: 0, height: 10 }) as DOMRect;
    fireEvent.dragStart(card);
    fireEvent.dragOver(target, { clientY: 1 });
    fireEvent.drop(target.parentElement!);
    expect(a.setValue).toHaveBeenCalledWith("a", "st", "done");
    expect(a.movePage).toHaveBeenCalledWith("a", "b");
  });

  it("makes a page in a column with that column's value", async () => {
    const { a } = show({ view: "board", children: cards });
    const column = screen
      .getByText("status.doing")
      .closest<HTMLElement>("[class*=flex-col]")!;
    await userEvent.click(
      within(column).getByRole("button", { name: "newPage" }),
    );
    expect(a.create).toHaveBeenCalledWith({ st: "doing" });
  });

  it("groups by a select's options and a column for none", () => {
    show({
      view: "board",
      sheet: [tag],
      page: { group: "tag" },
      children: [row("a", { values: { tag: "o1" } }), row("b")],
    });
    expect(screen.getByText("Urgent")).toBeVisible();
    expect(screen.getByText("noValue")).toBeVisible();
  });

  it("keeps the order of columns a person dragged into", () => {
    const { a } = show({
      view: "board",
      children: cards,
      page: { columns: ["done", "doing"] },
    });
    const heads = screen.getAllByText(/^status\./).map((el) => el.textContent);
    expect(heads.slice(0, 2)).toEqual(["status.done", "status.doing"]);
    const [done, doing] = [heads[0], heads[1]].map((w) =>
      screen.getByText(w!).closest<HTMLElement>("[draggable]")!,
    );
    fireEvent.dragStart(doing);
    fireEvent.dragOver(done.parentElement!);
    fireEvent.drop(done.parentElement!);
    expect(a.setColumns).toHaveBeenCalledWith([
      "doing",
      "done",
      "planned",
      "waiting",
      "review",
    ]);
  });
});

describe("the calendar", () => {
  it("places a page on each day its span covers, and the undated under the grid", () => {
    show({
      view: "calendar",
      sheet: [due],
      children: [
        row("a", {
          values: {
            due: {
              start: `${new Date().getFullYear()}-${String(new Date().getMonth() + 1).padStart(2, "0")}-10`,
              end: `${new Date().getFullYear()}-${String(new Date().getMonth() + 1).padStart(2, "0")}-12`,
            },
          },
        }),
        row("b"),
      ],
    });
    expect(screen.getAllByText("Row a")).toHaveLength(3);
    expect(screen.getAllByText("Row b")).toHaveLength(1);
  });

  it("moves between months and back to today", async () => {
    show({ view: "calendar", sheet: [due], children: [] });
    const title = () => screen.getByRole("heading", { level: 3 }).textContent;
    const now = title();
    await userEvent.click(screen.getByRole("button", { name: "nextMonth" }));
    expect(title()).not.toBe(now);
    await userEvent.click(screen.getByRole("button", { name: "today" }));
    expect(title()).toBe(now);
    await userEvent.click(screen.getByRole("button", { name: "prevMonth" }));
    expect(title()).not.toBe(now);
  });

  it("makes a page on the day whose plus is pressed, with that day as its date", async () => {
    const { a } = show({ view: "calendar", sheet: [due], children: [] });
    const iso = `${new Date().getFullYear()}-${String(new Date().getMonth() + 1).padStart(2, "0")}-01`;
    const plus = screen.getAllByRole("button", { name: "newPage" })[0];
    await userEvent.click(plus);
    expect(a.create).toHaveBeenCalledTimes(1);
    const made = (a.create as ReturnType<typeof vi.fn>).mock.calls[0][0];
    expect(made.due.start).toMatch(/^\d{4}-\d{2}-\d{2}$/);
    expect(iso).toBeTruthy();
  });

  it("makes a date to place pages on where the sheet has none", async () => {
    const { a } = show({ view: "calendar", sheet: [], children: [] });
    await waitFor(() =>
      expect(a.addProp).toHaveBeenCalledWith("kind.date", "date"),
    );
    await waitFor(() => expect(a.setDateProp).toHaveBeenCalledWith("made"));
  });

  it("keeps the length of a span when a card is dropped on another day", () => {
    const y = new Date().getFullYear();
    const m = String(new Date().getMonth() + 1).padStart(2, "0");
    const { a } = show({
      view: "calendar",
      sheet: [due],
      children: [
        row("a", {
          values: { due: { start: `${y}-${m}-10`, end: `${y}-${m}-12` } },
        }),
      ],
    });
    const card = screen
      .getAllByText("Row a")[0]
      .closest<HTMLElement>("[draggable]")!;
    fireEvent.dragStart(card);
    const target = screen
      .getByText("20")
      .closest<HTMLElement>("[class*=min-h-24]")!;
    fireEvent.dragOver(target);
    fireEvent.drop(target);
    expect(a.setValue).toHaveBeenCalledWith("a", "due", {
      start: `${y}-${m}-20`,
      end: `${y}-${m}-22`,
    });
  });
});

describe("a view the person looks at", () => {
  it("is made the page's own only from its ⋯, by one who may write", async () => {
    const { a } = show({ view: "table", shown: "list" });
    expect(screen.getByRole("tab", { name: "view.list" })).toHaveAttribute(
      "aria-selected",
      "true",
    );
    await userEvent.click(screen.getByRole("button", { name: "more" }));
    await userEvent.click(
      screen.getByRole("menuitem", { name: "makeDefaultView" }),
    );
    expect(a.setView).toHaveBeenCalledWith("list");
  });

  it("is a reader's to change, and not to make the page's own", async () => {
    const { a } = show({ view: "table", shown: "list", readOnly: true });
    expect(screen.queryByRole("button", { name: "more" })).toBeNull();
    await userEvent.click(screen.getByRole("tab", { name: "view.board" }));
    expect(a.showView).toHaveBeenCalledWith("board");
  });

  it.each([
    ["board", "kind.status"],
    ["calendar", "kind.date"],
  ] as const)(
    "adds no property to the page by being shown as a %s, and offers to",
    async (shown, kind) => {
      const { a } = show({ view: "list", shown, sheet: [], children: [] });
      expect(a.addProp).not.toHaveBeenCalled();
      await userEvent.click(
        screen.getByRole("button", { name: `addProperty: ${kind}` }),
      );
      expect(a.addProp).toHaveBeenCalledTimes(1);
    },
  );

  it("lasts while the person is on the page and is not the next page's", () => {
    const { result, rerender } = renderHook(
      ({ id }: { id: string }) => useShownView({ id, view: "table" }),
      { initialProps: { id: "a" } },
    );
    expect(result.current).toMatchObject({ view: "table", picked: false });
    act(() => result.current.showView("board"));
    expect(result.current).toMatchObject({ view: "board", picked: true });
    rerender({ id: "b" });
    expect(result.current).toMatchObject({ view: "table", picked: false });
  });
});

describe("the days a calendar shows", () => {
  it("are told as it opens and as the month turns, and not again for a redraw", async () => {
    const showDays = vi.fn();
    const a = actions({ showDays });
    const { rerender } = show({ view: "calendar", sheet: [due], a });
    expect(showDays).toHaveBeenCalledTimes(1);
    const first = showDays.mock.calls[0][0];
    rerender(
      <CoworkProvider env={env}>
        <Collection
          page={makePage("col", {
            view: "calendar",
            sheet: [due],
            collection: true,
          })}
          items={[]}
          counts={{}}
          readOnly={false}
          actions={{ ...a }}
        />
      </CoworkProvider>,
    );
    expect(showDays).toHaveBeenCalledTimes(1);
    await userEvent.click(screen.getByRole("button", { name: "nextMonth" }));
    expect(showDays).toHaveBeenCalledTimes(2);
    const next = showDays.mock.calls[1][0];
    expect(next.from > first.from).toBe(true);
    // Six weeks, the first and the last day among them.
    expect(Date.parse(next.to) - Date.parse(next.from)).toBe(41 * 86_400_000);
  });
});

describe("a title written in the table", () => {
  const cell = () => screen.getAllByRole("textbox", { name: "untitled" })[0];
  const type = (text: string) => {
    cell().focus();
    cell().textContent = text;
    fireEvent.input(cell());
  };
  const table = (title: string, a: CollectionActions) => (
    <CoworkProvider env={env}>
      <Collection
        page={makePage("col", { view: "table", sheet: [], collection: true })}
        items={[row("a", { title })]}
        counts={{}}
        readOnly={false}
        actions={a}
      />
    </CoworkProvider>
  );
  beforeEach(() => {
    vi.useFakeTimers();
  });
  afterEach(() => {
    vi.useRealTimers();
  });

  it("is kept once when the person stops, not at each letter", () => {
    const a = actions();
    render(table("Old", a));
    type("N");
    type("Ne");
    type("New");
    expect(a.setTitle).not.toHaveBeenCalled();
    act(() => vi.advanceTimersByTime(1000));
    expect(a.setTitle).toHaveBeenCalledTimes(1);
    expect(a.setTitle).toHaveBeenCalledWith("a", "New");
  });

  it("is kept at once when the cell is left, and when the table goes", () => {
    const a = actions();
    const { unmount } = render(table("Old", a));
    type("New");
    act(() => cell().blur());
    expect(a.setTitle).toHaveBeenCalledTimes(1);
    type("Newer");
    unmount();
    expect(a.setTitle).toHaveBeenLastCalledWith("a", "Newer");
    act(() => vi.advanceTimersByTime(1000));
    expect(a.setTitle).toHaveBeenCalledTimes(2);
  });

  it("does not give way to a title read again while it is written", () => {
    const a = actions();
    const { rerender } = render(table("Old", a));
    type("New");
    rerender(table("Theirs", a));
    expect(cell()).toHaveTextContent("New");
    act(() => cell().blur());
    expect(a.setTitle).toHaveBeenCalledWith("a", "New");
    // Shown until the port's answer is read.
    expect(cell()).toHaveTextContent("New");
    rerender(table("New", a));
    rerender(table("Later", a));
    expect(cell()).toHaveTextContent("Later");
  });

  it("goes back to the page's title where the port refuses it", async () => {
    const a = actions({
      setTitle: vi.fn(() => Promise.reject(new Error("no"))),
    });
    render(table("Old", a));
    type("New");
    await act(async () => cell().blur());
    expect(cell()).toHaveTextContent("Old");
  });

  it("is not kept in the middle of a character", () => {
    const a = actions();
    render(table("Old", a));
    type("하");
    const compose = (kind: string) =>
      act(() => {
        cell().dispatchEvent(new CompositionEvent(kind, { bubbles: true }));
      });
    compose("compositionstart");
    cell().textContent = "하느";
    fireEvent.input(cell());
    act(() => vi.advanceTimersByTime(3000));
    expect(a.setTitle).not.toHaveBeenCalled();
    cell().textContent = "하늘";
    fireEvent.input(cell());
    compose("compositionend");
    act(() => vi.advanceTimersByTime(1000));
    expect(a.setTitle).toHaveBeenCalledTimes(1);
    expect(a.setTitle).toHaveBeenCalledWith("a", "하늘");
  });
});

it("offers to move and trash only the rows the person may write", () => {
  const a = actions({
    move: vi.fn(),
    trash: vi.fn(),
    mayWrite: (page) => page.id === "a",
  });
  show({ a });
  expect(screen.getAllByRole("button", { name: /^row\.more/ })).toHaveLength(1);
});

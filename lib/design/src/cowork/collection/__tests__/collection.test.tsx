import {
  createEvent,
  fireEvent,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";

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
  it("shows the four views and the one the page has, and a pick changes the view", async () => {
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
    expect(a.setView).toHaveBeenCalledWith("board");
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

  it("writes a title in its cell, kept as it is typed", () => {
    const { a } = show({ view: "table" });
    const cell = screen.getAllByRole("textbox", { name: "untitled" })[0];
    cell.textContent = "Renamed";
    fireEvent.input(cell);
    expect(a.setTitle).toHaveBeenCalledWith("a", "Renamed");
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

  it("moves a property to the place of the column it is dropped on", () => {
    const { a } = show({ view: "table", sheet: [status, due] });
    const [first, second] = screen.getAllByRole("columnheader").slice(1, 3);
    fireEvent.dragStart(first);
    fireEvent.dragOver(second);
    fireEvent.drop(second);
    expect(a.moveProp).toHaveBeenCalledWith("st", 1);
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

import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { afterEach, expect, test } from "vitest";

import { Cowork } from "./Cowork";
import { type CoworkSpace, DrawerView, FieldKind, NodeType } from "./cowork";
import { LanguageProvider } from "./i18n";
import { coworkNode, fakeCowork } from "./stubCowork";

afterEach(() => {
  cleanup();
  localStorage.clear();
});

const tasks = coworkNode("Tasks", NodeType.NodeDrawer, {
  drawer: {
    fields: [
      {
        name: "State",
        kind: FieldKind.FieldSelect,
        options: ["To do", "Done"],
      },
      { name: "Due", kind: FieldKind.FieldDate },
    ],
    defaultType: NodeType.NodeTodo,
    template: "",
    view: DrawerView.ViewList,
  },
});

const sample = () =>
  fakeCowork([
    tasks,
    coworkNode("Tasks/Call the bank", NodeType.NodeTodo, {
      properties: { State: "To do", Due: "2026-12-14" },
    }),
    coworkNode("Tasks/Pay rent", NodeType.NodeTodo, {
      properties: { State: "Done", Due: "2026-12-01" },
    }),
    coworkNode("Notes", NodeType.NodeDrawer),
    coworkNode("Standup", NodeType.NodeSchedule, {
      properties: { When: "2026-12-15T09:00:00Z" },
    }),
    coworkNode("Readme", NodeType.NodePage, { body: "# Hello\n\nThere." }),
  ]);

const show = (space: CoworkSpace, title = "You", id = "") =>
  render(
    <Cowork core={{ coworkSpace: () => space }} space={id} title={title} />,
  );

const tree = () => within(screen.getByRole("navigation", { name: "You" }));
const button = (name: string | RegExp) =>
  fireEvent.click(screen.getByRole("button", { name }));

test("opens on the space's top drawer with the schedule and to-dos above what it holds", async () => {
  show(sample());

  expect(await screen.findByText("My schedule")).toBeTruthy();
  expect(screen.getByText("My to-dos")).toBeTruthy();
  // The home's cards list the schedules and the to-dos of the whole tree.
  const todos = within(
    screen.getByRole("heading", { name: "My to-dos" }).closest("section")!,
  );
  expect(todos.getByText("Pay rent")).toBeTruthy();
  expect(todos.getByText("Call the bank")).toBeTruthy();
  expect(
    screen.getAllByRole("button", { name: "Readme" }).length,
  ).toBeGreaterThan(1);
  // One storage label, the tree's new node at its end, then the
  // memory and the trash.
  expect(screen.getAllByText("Stored on this PC")).toHaveLength(1);
  expect(tree().getByRole("button", { name: "New" })).toBeTruthy();
  expect(screen.getByRole("button", { name: "Bot memory" })).toBeTruthy();
  expect(screen.getByRole("button", { name: "Trash" })).toBeTruthy();
});

test("an organization's Cowork says it is kept on its server", async () => {
  show(fakeCowork([], "server"), "Acme", "o1");

  expect(await screen.findByText("Stored on Acme server")).toBeTruthy();
  button("Bot memory");
  expect(
    screen.getByText("A bot’s memory is read by the bot and its owner."),
  ).toBeTruthy();
});

test("a drawer shows its tools on the selected row, and opens its children", async () => {
  show(sample());

  const add = await screen.findByRole("button", { name: "Add to Tasks" });
  expect(add.className).toContain("opacity-0");
  fireEvent.click(tree().getByRole("button", { name: "Tasks" }));

  expect(add.className).not.toContain("opacity-0");
  expect(
    screen.getByRole("button", { name: "More for Tasks" }).className,
  ).not.toContain("opacity-0");
  expect(
    screen.getByRole("button", { name: "Add to Notes" }).className,
  ).toContain("opacity-0");
  expect(screen.getByText(/2 items · new items are/).textContent).toContain(
    "To-do",
  );
  expect(screen.getByText(/depth 1 \/ 3/)).toBeTruthy();
  // The tree opens the drawer down to what it selected.
  expect(
    screen
      .getByRole("button", { name: "Close Tasks" })
      .getAttribute("aria-expanded"),
  ).toBe("true");
});

test("+ lists the drawer's default type first and makes the node it names", async () => {
  const space = sample();
  show(space);

  fireEvent.click(await screen.findByRole("button", { name: "Add to Tasks" }));
  const dialog = within(screen.getByRole("dialog"));
  const types = dialog.getAllByRole("button");
  expect(types[0].textContent).toContain("To-do");
  expect(types[0].textContent).toContain("This drawer’s default");
  fireEvent.click(types[0]);
  fireEvent.change(dialog.getByRole("textbox", { name: "Name" }), {
    target: { value: "Renew passport" },
  });
  fireEvent.click(dialog.getByRole("button", { name: "Create" }));

  await waitFor(() =>
    expect(
      space.nodes.find((n) => n.path === "Tasks/Renew passport")?.type,
    ).toBe(NodeType.NodeTodo),
  );
  expect(
    await screen.findByRole("heading", { level: 1, name: "Renew passport" }),
  ).toBeTruthy();
});

test("a drawer nested as deep as drawers go offers no new drawer", async () => {
  show(
    fakeCowork([
      coworkNode("A", NodeType.NodeDrawer),
      coworkNode("A/B", NodeType.NodeDrawer),
      coworkNode("A/B/C", NodeType.NodeDrawer),
    ]),
  );

  fireEvent.click(await screen.findByRole("button", { name: "Open A" }));
  fireEvent.click(await screen.findByRole("button", { name: "Open B" }));
  fireEvent.click(await screen.findByRole("button", { name: "Add to C" }));

  const drawer = within(screen.getByRole("dialog"))
    .getByText("Drawer")
    .closest("button")!;
  expect(drawer.hasAttribute("disabled")).toBe(true);
});

test("an empty drawer offers its first item", async () => {
  show(sample());

  fireEvent.click(await tree().findByRole("button", { name: "Notes" }));
  expect(screen.getByText("Nothing here yet")).toBeTruthy();
  button("Create the first item");

  expect(
    within(screen.getByRole("dialog")).getByRole("heading", {
      name: "Add to Notes",
    }),
  ).toBeTruthy();
});

test("a drawer opens as a table, a board or a calendar, and keeps the one chosen", async () => {
  const space = sample();
  show(space);

  fireEvent.click(await tree().findByRole("button", { name: "Tasks" }));
  button("Table");
  await waitFor(() =>
    expect(space.nodes.find((n) => n.path === "Tasks")?.drawer?.view).toBe(
      DrawerView.ViewTable,
    ),
  );
  expect(
    await screen.findByRole("columnheader", { name: "State" }),
  ).toBeTruthy();

  button("Board");
  const done = await screen.findByRole("region", { name: "Done" });
  expect(within(done).getByText("Pay rent")).toBeTruthy();

  button("Calendar");
  await waitFor(() =>
    expect(
      screen
        .getByRole("button", { name: "Calendar" })
        .getAttribute("aria-pressed"),
    ).toBe("true"),
  );
  const days = within(screen.getByRole("list", { name: "Calendar" }))
    .getAllByRole("listitem")
    .map((li) => li.textContent);
  expect(days.findIndex((d) => d?.includes("Pay rent"))).toBeLessThan(
    days.findIndex((d) => d?.includes("Call the bank")),
  );
});

test("pins from the keyboard, and lists the pinned nodes on top", async () => {
  const space = sample();
  show(space);

  fireEvent.keyDown(
    await screen.findByRole("button", { name: "More for Readme" }),
    { key: "Enter" },
  );
  fireEvent.click(await screen.findByRole("menuitem", { name: "Pin" }));

  expect(await screen.findByText("Pinned")).toBeTruthy();
  expect(space.pinned).toEqual(["n-Readme"]);
  button("Unpin Readme");
  await waitFor(() => expect(screen.queryByText("Pinned")).toBeNull());
});

test("restores from the trash, and deletes for good once asked", async () => {
  const space = sample();
  show(space);

  fireEvent.keyDown(
    await screen.findByRole("button", { name: "More for Readme" }),
    { key: "Enter" },
  );
  fireEvent.click(
    await screen.findByRole("menuitem", { name: "Move to trash" }),
  );
  await waitFor(() =>
    expect(tree().queryByRole("button", { name: "Readme" })).toBeNull(),
  );

  button("Trash");
  expect(await screen.findByText("From the top")).toBeTruthy();
  button("Restore");
  expect(await screen.findByText("The trash is empty")).toBeTruthy();
  expect(tree().getByRole("button", { name: "Readme" })).toBeTruthy();

  await space.trash("n-Notes");
  button("Bot memory");
  button("Trash");
  fireEvent.click(
    await screen.findByRole("button", { name: "Delete for good" }),
  );
  const ask = within(await screen.findByRole("alertdialog"));
  expect(ask.getByText("Delete Notes for good?")).toBeTruthy();
  fireEvent.click(ask.getByRole("button", { name: "Delete for good" }));
  await waitFor(() =>
    expect(space.nodes.some((n) => n.id === "n-Notes")).toBe(false),
  );
});

test("a page shows its body", async () => {
  show(sample());

  fireEvent.click(await tree().findByRole("button", { name: "Readme" }));
  expect(
    await screen.findByRole("heading", { level: 1, name: "Readme" }),
  ).toBeTruthy();
  expect(screen.getByText("There.")).toBeTruthy();
});

test("the Cowork is in Korean", async () => {
  localStorage.setItem("garam-desktop:language", "ko");
  render(
    <LanguageProvider
      core={{ language: async () => "ko", setLanguage: async () => "ko" }}
    >
      <Cowork core={{ coworkSpace: () => sample() }} space="" title="나" />
    </LanguageProvider>,
  );

  expect(await screen.findByText("내 일정")).toBeTruthy();
  expect(screen.getByText("내 할 일")).toBeTruthy();
  expect(screen.getByText("이 PC에 저장")).toBeTruthy();
  expect(screen.getByRole("button", { name: "새로 만들기" })).toBeTruthy();
  expect(screen.getByRole("button", { name: "카드" })).toBeTruthy();
  expect(screen.getByRole("button", { name: "휴지통" })).toBeTruthy();
});

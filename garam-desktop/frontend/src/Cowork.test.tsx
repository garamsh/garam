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
import {
  type CoworkSpace,
  DrawerView,
  FieldKind,
  NodeType,
  RunOutcome,
  TodoStatus,
} from "./cowork";
import { LanguageProvider } from "./i18n";
import type { LiveEditor } from "./liveEditor";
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

test("lists a to-do with no due date with no empty column before its name", async () => {
  show(fakeCowork([coworkNode("Plan", NodeType.NodeTodo)]));

  const todos = within(
    (await screen.findByRole("heading", { name: "My to-dos" })).closest(
      "section",
    )!,
  );
  const row = todos.getByRole("button", { name: /Plan/ });
  expect(row.firstElementChild?.textContent).toBe("Plan");
});

test("names the space once at its top, and the way back once inside a drawer", async () => {
  show(sample());

  expect(await screen.findByRole("heading", { name: "You" })).toBeTruthy();
  expect(
    screen.queryByRole("navigation", { name: "Where you are" }),
  ).toBeNull();

  fireEvent.click(tree().getByRole("button", { name: "Tasks" }));
  const where = await screen.findByRole("navigation", {
    name: "Where you are",
  });
  expect(within(where).getByRole("button", { name: "You" })).toBeTruthy();
  expect(screen.getByRole("heading", { name: "Tasks" })).toBeTruthy();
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
  expect(screen.queryByText(/2 items · new items are/)).toBeNull();
  // The tree opens the drawer down to what it selected.
  expect(
    screen
      .getByRole("button", { name: "Close Tasks" })
      .getAttribute("aria-expanded"),
  ).toBe("true");
});

test("+ asks the name and the type in one step, the drawer's default chosen", async () => {
  const space = sample();
  show(space);

  fireEvent.click(await screen.findByRole("button", { name: "Add to Tasks" }));
  const dialog = within(screen.getByRole("dialog"));
  const chosen = dialog
    .getAllByRole("radio")
    .filter((one) => (one as HTMLInputElement).checked);
  expect(chosen).toHaveLength(1);
  expect(chosen[0].closest("label")?.textContent).toContain("To-do");
  expect(chosen[0].closest("label")?.textContent).toContain(
    "This drawer’s default",
  );
  expect(dialog.queryByText(/depth/)).toBeNull();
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

test("a new page opens with its body being written, where a new to-do opens to read", async () => {
  const space = sample();
  show(space);

  // Control: the to-do made opens with no editor.
  fireEvent.click(await screen.findByRole("button", { name: "Add to Tasks" }));
  let dialog = within(screen.getByRole("dialog"));
  fireEvent.change(dialog.getByRole("textbox", { name: "Name" }), {
    target: { value: "Renew passport" },
  });
  fireEvent.click(dialog.getByRole("button", { name: "Create" }));
  await screen.findByRole("heading", { level: 1, name: "Renew passport" });
  expect(screen.queryByRole("combobox", { name: "Body" })).toBeNull();

  fireEvent.click(screen.getByRole("button", { name: "Add to Tasks" }));
  dialog = within(screen.getByRole("dialog"));
  fireEvent.change(dialog.getByRole("textbox", { name: "Name" }), {
    target: { value: "Notes" },
  });
  fireEvent.click(dialog.getByRole("radio", { name: /^Page/ }));
  fireEvent.click(dialog.getByRole("button", { name: "Create" }));

  await screen.findByRole("heading", { level: 1, name: "Notes" });
  expect(await screen.findByRole("combobox", { name: "Body" })).toBeTruthy();
  // Nothing links a page just made, and nothing says so.
  expect(screen.queryByRole("region", { name: "Referenced in" })).toBeNull();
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

  const drawer = within(screen.getByRole("dialog")).getByRole("radio", {
    name: /^Drawer/,
  });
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

test("a canvas, as a document drawn on this PC became, is drawn and not shown as text", async () => {
  show(
    fakeCowork([
      coworkNode("Sketch", NodeType.NodeCanvas, { body: "not a canvas" }),
    ]),
  );

  fireEvent.click(await tree().findByRole("button", { name: "Sketch" }));
  expect(await screen.findByText("This canvas can’t be read.")).toBeTruthy();
  expect(screen.getByText("not a canvas").tagName).toBe("PRE");
});

test("a page edited live opens its editor and Done sends what is left", async () => {
  const edits: string[] = [];
  let closed = 0;
  const editor: LiveEditor = {
    text: () => "Live body",
    replace: (next) => void edits.push(next),
    onRemote: () => () => undefined,
    onState: () => () => undefined,
    close: async () => void closed++,
    leave: async () => undefined,
  };
  show({
    ...fakeCowork([coworkNode("Notes", NodeType.NodePage, { body: "Old" })]),
    live: async () => editor,
  });

  fireEvent.click(await tree().findByRole("button", { name: "Notes" }));
  fireEvent.click(await screen.findByRole("button", { name: "Edit" }));
  const box = await screen.findByRole("combobox", { name: "Body" });
  expect((box as HTMLTextAreaElement).value).toBe("Live body");
  fireEvent.change(box, { target: { value: "Live body, more" } });
  expect(edits).toEqual(["Live body, more"]);
  button("Done");

  await waitFor(() => expect(closed).toBe(1));
  await waitFor(() =>
    expect(screen.queryByRole("combobox", { name: "Body" })).toBeNull(),
  );
});

test("a page edited live that is left sends what is not sent yet, and lets go only where it cannot", async () => {
  const live = (fail: boolean) => {
    const calls: string[] = [];
    const editor: LiveEditor = {
      text: () => "Live body",
      replace: () => undefined,
      onRemote: () => () => undefined,
      onState: () => () => undefined,
      close: async () => {
        calls.push("close");
        if (fail) throw new Error("offline");
      },
      leave: async () => void calls.push("leave"),
    };
    return { calls, editor };
  };
  for (const [fail, expected] of [
    [false, ["close"]],
    [true, ["close", "leave"]],
  ] as const) {
    const { calls, editor } = live(fail);
    const view = show({
      ...fakeCowork([coworkNode("Notes", NodeType.NodePage, { body: "Old" })]),
      live: async () => editor,
    });
    fireEvent.click(await tree().findByRole("button", { name: "Notes" }));
    fireEvent.click(await screen.findByRole("button", { name: "Edit" }));
    await screen.findByRole("combobox", { name: "Body" });

    view.unmount();

    await waitFor(() => expect(calls).toEqual(expected));
  }
});

test("a page's body links a page with # and mentions with @, and the page linked lists it", async () => {
  const space = sample();
  show(space);

  fireEvent.click(await tree().findByRole("button", { name: "Readme" }));
  fireEvent.click(await screen.findByRole("button", { name: "Edit" }));
  const box = await screen.findByRole("combobox", { name: "Body" });
  fireEvent.change(box, { target: { value: "# Hi\nSee #Sta" } });
  const pages = within(
    screen.getByRole("listbox", { name: "Link a page · #" }),
  );
  fireEvent.click(pages.getByRole("option", { name: /Standup/ }));
  const linked = (box as HTMLTextAreaElement).value;
  expect(linked).toMatch(/^# Hi\nSee \[Standup\]\(node:[^)]+\) $/);
  fireEvent.change(box, { target: { value: `${linked}@Lo` } });
  const named = within(screen.getByRole("listbox", { name: "Mention · @" }));
  fireEvent.click(named.getByRole("option", { name: /Loa/ }));
  button("Save");

  expect(await screen.findByRole("button", { name: "# Standup" })).toBeTruthy();
  expect(screen.getByText("@Loa")).toBeTruthy();
  expect(screen.getByRole("heading", { name: "Hi" })).toBeTruthy();

  button("# Standup");
  const referenced = await screen.findByRole("region", {
    name: "Referenced in",
  });
  expect(
    await within(referenced).findByRole("button", { name: "# Readme" }),
  ).toBeTruthy();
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

const agendaSample = () =>
  fakeCowork([
    coworkNode("Work", NodeType.NodeDrawer, {
      drawer: {
        fields: [],
        defaultType: NodeType.NodeTodo,
        template: "",
        view: DrawerView.ViewTable,
      },
    }),
    coworkNode("Work/Weekly sync", NodeType.NodeSchedule, {
      schedule: {
        start: "2026-12-14T10:00:00Z",
        attendees: ["owner", "loa"],
      },
    }),
    coworkNode("Work/Ship", NodeType.NodeTodo, {
      todo: {
        accountable: "owner",
        assignee: "owner",
        status: TodoStatus.TodoPlanned,
        due: "2026-12-17",
        runs: [],
      },
    }),
    coworkNode("Work/Review", NodeType.NodeTodo, {
      todo: {
        accountable: "owner",
        assignee: "loa",
        status: TodoStatus.TodoWaiting,
        due: "2026-12-15",
        runs: [
          {
            bot: "loa",
            at: "2026-12-13T09:00:00Z",
            outcome: RunOutcome.RunFailed,
            note: "The build broke",
          },
        ],
      },
    }),
  ]);

test("the home lists the person's schedules and to-dos with their fields", async () => {
  show(agendaSample());

  const todos = within(
    (await screen.findByRole("heading", { name: "My to-dos" })).closest(
      "section",
    )!,
  );
  const rows = todos.getAllByRole("button");
  expect(rows[0].textContent).toContain("Review");
  expect(rows[0].textContent).toContain("Waiting");
  expect(rows[1].textContent).toContain("Ship");
  expect(rows[1].textContent).toContain("You");
  const schedule = within(
    screen.getByRole("heading", { name: "My schedule" }).closest("section")!,
  );
  expect(schedule.getByText("Weekly sync")).toBeTruthy();
  expect(schedule.getByText("Work")).toBeTruthy();
});

test("a drawer's table, board and calendar show the fixed fields", async () => {
  show(agendaSample());

  fireEvent.click(await tree().findByRole("button", { name: "Work" }));
  for (const column of ["Time", "Attendees", "Assignee", "Status", "Due"])
    expect(screen.getByRole("columnheader", { name: column })).toBeTruthy();
  expect(screen.getByRole("cell", { name: "You, Loa" })).toBeTruthy();

  button("Board");
  const waiting = within(
    await screen.findByRole("region", { name: "Waiting" }),
  );
  expect(waiting.getByText("Review")).toBeTruthy();
  expect(
    within(screen.getByRole("region", { name: "Planned" })).getByText("Ship"),
  ).toBeTruthy();

  button("Calendar");
  const calendar = within(
    await screen.findByRole("list", { name: "Calendar" }),
  );
  expect(calendar.getAllByRole("heading")).toHaveLength(3);
});

test("a to-do with no one assigned or accountable says who will answer for it", async () => {
  const space = agendaSample();
  space.nodes.push(
    coworkNode("Work/Draft", NodeType.NodeTodo, {
      todo: {
        accountable: "",
        assignee: "",
        status: TodoStatus.TodoPlanned,
        due: "",
        runs: [],
      },
    }),
  );
  show(space);

  fireEvent.click(await tree().findByRole("button", { name: "Open Work" }));
  fireEvent.click(tree().getByRole("button", { name: "Draft" }));

  expect(
    (await screen.findByText("Accountable")).nextSibling?.textContent,
  ).toBe("Whoever saves it");
});

test("a to-do given to a bot keeps the bot accountable, shows its runs and is marked done", async () => {
  const space = agendaSample();
  show(space);

  fireEvent.click(await tree().findByRole("button", { name: "Open Work" }));
  fireEvent.click(tree().getByRole("button", { name: "Ship" }));
  expect(await screen.findByText("No bot has run it yet")).toBeTruthy();
  fireEvent.change(screen.getByLabelText("Assignee"), {
    target: { value: "loa" },
  });
  expect(screen.getByText("Accountable").nextSibling?.textContent).toBe("Loa");
  button("Save");
  await waitFor(() =>
    expect(space.nodes.find((n) => n.name === "Ship")?.todo?.assignee).toBe(
      "loa",
    ),
  );
  expect(space.nodes.find((n) => n.name === "Ship")?.todo?.accountable).toBe(
    "loa",
  );
  expect(
    (await screen.findByRole("status")).textContent,
    "a save says it was saved",
  ).toBe("Saved");
  fireEvent.change(screen.getByLabelText("Assignee"), {
    target: { value: "" },
  });
  expect(screen.queryByRole("status"), "a change takes it back").toBeNull();
  fireEvent.change(screen.getByLabelText("Assignee"), {
    target: { value: "loa" },
  });

  fireEvent.click(await screen.findByRole("button", { name: "Mark done" }));
  await waitFor(() =>
    expect(space.nodes.find((n) => n.name === "Ship")?.todo?.status).toBe(
      TodoStatus.TodoDone,
    ),
  );

  fireEvent.click(tree().getByRole("button", { name: "Review" }));
  const runs = within(await screen.findByRole("list", { name: "Bot runs" }));
  expect(runs.getByText("The build broke")).toBeTruthy();
  expect(runs.getByText("Failed")).toBeTruthy();
});

test("a to-do changed under its screen is read again and saved over that", async () => {
  const space = agendaSample();
  const change = space.change;
  let moved = false;
  // The first save finds the to-do moved by a bot.
  space.change = async (id, next) => {
    if (moved) {
      expect(next.version).toBe((await space.node(id)).version);
      return change(id, next);
    }
    moved = true;
    space.nodes = space.nodes.map((n) =>
      n.id === id && n.todo
        ? {
            ...n,
            version: n.version + 1,
            todo: { ...n.todo, status: TodoStatus.TodoWaiting },
          }
        : n,
    );
    throw new Error("conflict", { cause: { code: "document.conflict" } });
  };
  show(space);

  fireEvent.click(await tree().findByRole("button", { name: "Open Work" }));
  fireEvent.click(tree().getByRole("button", { name: "Ship" }));
  fireEvent.change(await screen.findByLabelText("Assignee"), {
    target: { value: "loa" },
  });
  button("Save");

  expect((await screen.findByRole("alert")).textContent).toContain(
    "make your change again",
  );
  await waitFor(() =>
    expect((screen.getByLabelText("Status") as HTMLSelectElement).value).toBe(
      TodoStatus.TodoWaiting,
    ),
  );
  fireEvent.change(screen.getByLabelText("Assignee"), {
    target: { value: "loa" },
  });
  button("Save");
  await waitFor(() =>
    expect(space.nodes.find((n) => n.name === "Ship")?.todo?.assignee).toBe(
      "loa",
    ),
  );
});

test("a schedule's attendees and room are changed on its screen", async () => {
  const space = fakeCowork([
    coworkNode("Lobby", NodeType.NodeChatRoom),
    coworkNode("Sync", NodeType.NodeSchedule),
  ]);
  show(space);

  fireEvent.click(await tree().findByRole("button", { name: "Sync" }));
  fireEvent.change(await screen.findByLabelText("Add an attendee"), {
    target: { value: "loa" },
  });
  fireEvent.click(screen.getByRole("button", { name: "Remove You" }));
  fireEvent.change(screen.getByLabelText("Room"), {
    target: { value: "n-Lobby" },
  });
  button("Save");

  await waitFor(() =>
    expect(space.nodes.find((n) => n.name === "Sync")?.schedule).toMatchObject({
      attendees: ["loa"],
      room: "n-Lobby",
    }),
  );
});

test("a personal page is shared, commented on and exported (screen 09)", async () => {
  const space = sample();
  show(space);

  fireEvent.click(await tree().findByRole("button", { name: "Readme" }));
  await screen.findByRole("heading", { level: 1, name: "Readme" });
  expect(screen.queryByRole("button", { name: "Publish" })).toBeNull();
  expect(screen.queryByRole("region", { name: "Comments" })).toBeNull();

  fireEvent.click(await screen.findByRole("button", { name: "Share" }));
  const dialog = within(await screen.findByRole("dialog"));
  expect(
    dialog.getByText(/copy of this page is kept on garam.sh/),
  ).toBeTruthy();
  fireEvent.change(dialog.getByLabelText("Share with…"), {
    target: { value: "grn:acme/iam/user/bob" },
  });
  fireEvent.change(dialog.getByLabelText("What Bob may do"), {
    target: { value: "edit" },
  });
  fireEvent.click(dialog.getByRole("button", { name: "Save" }));
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  expect(space.sharings.get("n-Readme")?.shares).toMatchObject([
    { recipient: "grn:acme/iam/user/bob", role: "edit" },
  ]);

  const comments = within(
    await screen.findByRole("region", { name: "Comments" }),
  );
  fireEvent.change(comments.getByLabelText("Comment on Readme"), {
    target: { value: "Looks good" },
  });
  fireEvent.click(comments.getByRole("button", { name: "Comment" }));
  expect(await comments.findByText("Looks good")).toBeTruthy();

  let saved = "";
  const was = URL.createObjectURL;
  URL.createObjectURL = (blob: Blob) => {
    void blob.text().then((text) => {
      saved = text;
    });
    return "blob:readme";
  };
  URL.revokeObjectURL = () => undefined;
  try {
    fireEvent.pointerDown(
      screen.getByRole("button", { name: "Export Readme" }),
      { button: 0, ctrlKey: false },
    );
    fireEvent.click(
      await screen.findByRole("menuitem", { name: "Markdown (.md)" }),
    );
    await waitFor(() => expect(saved).toBe("# Readme\n\n# Hello\n\nThere."));
  } finally {
    URL.createObjectURL = was;
  }
});

test("an organization's page is published at a public link and unpublished", async () => {
  const space = fakeCowork(
    [coworkNode("Plan", NodeType.NodePage, { body: "Ship it." })],
    "server",
  );
  show(space, "Acme", "acme");

  fireEvent.click(
    await within(
      await screen.findByRole("navigation", { name: "Acme" }),
    ).findByRole("button", { name: "Plan" }),
  );
  fireEvent.click(await screen.findByRole("button", { name: "Publish" }));
  let dialog = within(await screen.findByRole("dialog"));
  fireEvent.click(dialog.getByRole("button", { name: "Publish" }));
  expect(
    ((await dialog.findByLabelText("Public link")) as HTMLInputElement).value,
  ).toBe("https://garam.example/p/token-n-Plan");
  fireEvent.click(dialog.getByRole("button", { name: "Done" }));
  expect(await screen.findByRole("button", { name: "Published" })).toBeTruthy();

  fireEvent.click(screen.getByRole("button", { name: "Published" }));
  dialog = within(await screen.findByRole("dialog"));
  fireEvent.click(dialog.getByRole("button", { name: "Unpublish" }));
  await waitFor(() =>
    expect(space.sharings.get("n-Plan")?.publicLink).toBeUndefined(),
  );
  fireEvent.click(dialog.getByRole("button", { name: "Done" }));
  // An organization's page is commented on whoever it is shared with.
  expect(await screen.findByRole("region", { name: "Comments" })).toBeTruthy();
});

test("a personal page is asked of a bot, and a schedule has no ask", async () => {
  const space = sample();
  show(space);

  fireEvent.click(await tree().findByRole("button", { name: "Standup" }));
  await screen.findByRole("heading", { level: 1, name: "Standup" });
  expect(screen.queryByRole("button", { name: "Ask a bot" })).toBeNull();

  fireEvent.click(await tree().findByRole("button", { name: "Readme" }));
  await screen.findByRole("heading", { level: 1, name: "Readme" });
  fireEvent.click(screen.getByRole("button", { name: "Ask a bot" }));
  const dialog = within(await screen.findByRole("dialog"));
  expect(dialog.getByText(/Markdown file in your chat/)).toBeTruthy();
  await dialog.findByRole("option", { name: "Loa" });
  fireEvent.change(dialog.getByLabelText("Bot"), { target: { value: "loa" } });
  fireEvent.change(dialog.getByLabelText("Question"), {
    target: { value: "What does it say?" },
  });
  fireEvent.click(dialog.getByRole("button", { name: "Send" }));

  expect(await screen.findByText("Sent to Loa.")).toBeTruthy();
  expect(screen.queryByRole("dialog")).toBeNull();
  expect(space.asked).toEqual([
    { bot: "loa", id: "n-Readme", question: "What does it say?" },
  ]);
});

test("an organization's refusal to hand its page to a bot is said and nothing is sent", async () => {
  const space = fakeCowork(
    [coworkNode("Plan", NodeType.NodePage, { body: "Ship it." })],
    "server",
  );
  space.refuseAsk = new Error("refused", {
    cause: { code: "documentask.refused" },
  });
  show(space, "Acme", "acme");

  fireEvent.click(
    await within(
      await screen.findByRole("navigation", { name: "Acme" }),
    ).findByRole("button", { name: "Plan" }),
  );
  fireEvent.click(await screen.findByRole("button", { name: "Ask a bot" }));
  const dialog = within(await screen.findByRole("dialog"));
  expect(dialog.getByText(/server first decides/)).toBeTruthy();
  await dialog.findByRole("option", { name: "Loa" });
  fireEvent.change(dialog.getByLabelText("Bot"), { target: { value: "loa" } });
  fireEvent.change(dialog.getByLabelText("Question"), {
    target: { value: "Summarize" },
  });
  fireEvent.click(dialog.getByRole("button", { name: "Send" }));

  expect((await dialog.findByRole("alert")).textContent).toBe(
    "The organization does not allow this bot to be handed this page.",
  );
  expect(space.asked).toEqual([]);
});

test("a page's unsaved writing outlasts leaving the screen, and Cancel asks before dropping it", async () => {
  const space = sample();
  const first = show(space);

  fireEvent.click(await tree().findByRole("button", { name: "Readme" }));
  fireEvent.click(await screen.findByRole("button", { name: "Edit" }));
  fireEvent.change(await screen.findByRole("combobox", { name: "Body" }), {
    target: { value: "# Hello\n\nHalf a thought" },
  });
  first.unmount();

  show(space);
  fireEvent.click(await tree().findByRole("button", { name: "Readme" }));
  const box = await screen.findByRole("combobox", { name: "Body" });
  expect((box as HTMLTextAreaElement).value).toBe("# Hello\n\nHalf a thought");

  button("Cancel");
  const ask = await screen.findByRole("alertdialog", {
    name: "Discard what you wrote?",
  });
  fireEvent.click(within(ask).getByRole("button", { name: "Keep writing" }));
  await waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull());
  expect(
    (screen.getByRole("combobox", { name: "Body" }) as HTMLTextAreaElement)
      .value,
  ).toBe("# Hello\n\nHalf a thought");

  button("Cancel");
  fireEvent.click(
    within(await screen.findByRole("alertdialog")).getByRole("button", {
      name: "Discard",
    }),
  );
  await waitFor(() =>
    expect(screen.queryByRole("combobox", { name: "Body" })).toBeNull(),
  );
  expect(screen.getByText("There.")).toBeTruthy();
  expect(space.nodes.find((n) => n.name === "Readme")?.body).toBe(
    "# Hello\n\nThere.",
  );
});

test("Ctrl+Enter saves a page where it is written", async () => {
  const space = sample();
  show(space);

  fireEvent.click(await tree().findByRole("button", { name: "Readme" }));
  fireEvent.click(await screen.findByRole("button", { name: "Edit" }));
  const box = await screen.findByRole("combobox", { name: "Body" });
  fireEvent.change(box, { target: { value: "# Hello\n\n- [x] Done it" } });
  fireEvent.keyDown(box, { key: "Enter", ctrlKey: true });

  await waitFor(() =>
    expect(space.nodes.find((n) => n.name === "Readme")?.body).toBe(
      "# Hello\n\n- [x] Done it",
    ),
  );
  const done = await screen.findByRole("checkbox");
  expect((done as HTMLInputElement).checked).toBe(true);
  expect(done.closest("li")?.textContent).toBe("Done it");
});

import { linkTo } from "@garam/design/lib/references";
import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import type { FilePort } from "@garam/design/cowork/files/port";
import { forgetUnsent } from "@garam/design/cowork/window/unsent";
import { afterEach, beforeEach, expect, test, vi } from "vitest";

import type { Writing } from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/document";
import type { WritingCalls } from "./coworkDrafts";
import { CloseGuard } from "../computer/CloseGuard";
import { Cowork } from "./Cowork";
import { type CoworkOpening, dropCowork, keepCowork } from "./coworkKept";
import {
  type CoworkSpace,
  DrawerView,
  NodeType,
  RunOutcome,
  ShareRole,
  TodoStatus,
} from "../core/coworkCore";
import { LanguageProvider } from "../i18n";
import { stubCore } from "../testing/stubCore";
import { LINUX, PlatformContext } from "../lib/platform";
import type { StoredPage } from "../core/coworkCore";
import { coworkNode, fakeCowork } from "../testing/stubCowork";
import { taskCalls } from "../core/tasks";

beforeEach(() => {
  // jsdom lays nothing out: a range has no box of its own, and nothing
  // is measured or scrolled.
  vi.stubGlobal(
    "ResizeObserver",
    class {
      observe() {}
      unobserve() {}
      disconnect() {}
    },
  );
  Element.prototype.scrollIntoView = vi.fn();
  Range.prototype.getClientRects = () =>
    [] as unknown as ReturnType<Range["getClientRects"]>;
  Range.prototype.getBoundingClientRect = () => new DOMRect(0, 0, 0, 0);
});

afterEach(() => {
  cleanup();
  localStorage.clear();
});

const sample = () =>
  fakeCowork([
    coworkNode("Tasks", NodeType.NodeDrawer),
    coworkNode("Tasks/Call the bank", NodeType.NodeTodo),
    coworkNode("Standup", NodeType.NodeSchedule),
    coworkNode("Readme", NodeType.NodePage, { body: "# Hello\n\nThere." }),
  ]);

vi.mock("@garam/design/cowork/window/unsent", async (original) => ({
  ...(await original<object>()),
  forgetUnsent: vi.fn(),
}));

const openLink = vi.fn();
// Somebody the space no longer lists.
const LEFT = "grn:root/iam/user/u-left";
const show = (space: CoworkSpace, title = "You", id = "") => {
  const core = { coworkSpace: () => space };
  const screenOf = (opening?: CoworkOpening) => (
    <Cowork
      openLink={openLink}
      account="grn:user:sam"
      core={core}
      space={id}
      title={title}
      opening={opening}
    />
  );
  const { rerender } = render(screenOf());
  // What the app's menu or palette asks of the Cowork.
  return (opening: CoworkOpening) => rerender(screenOf(opening));
};

// Types "/" and `query` into the page's last line, opening its menu.
const command = (query: string) => {
  const el = screen.getAllByRole("textbox", { name: "Text" }).at(-1)!;
  for (const typed of ["/", `/${query}`]) {
    el.textContent = typed;
    const range = document.createRange();
    range.setStart(el.firstChild!, typed.length);
    getSelection()!.removeAllRanges();
    getSelection()!.addRange(range);
    fireEvent.input(el);
  }
};
const slash = (query: string, name: RegExp) => {
  command(query);
  fireEvent.click(screen.getByRole("option", { name }));
};

// A row of the page tree, by its page's title.
const row = async (name: string) =>
  within(await screen.findByRole("tree")).findByRole("treeitem", {
    name: new RegExp(`^${name}`),
  });
const unfold = async (name: string) => {
  fireEvent.keyDown(await row(name), { key: "ArrowRight" });
};
const button = (name: string | RegExp) =>
  fireEvent.click(screen.getByRole("button", { name }));
const more = async () => {
  fireEvent.keyDown(await screen.findByRole("button", { name: "More" }), {
    key: "Enter",
  });
};

// The ⋯ of a tree row, opened: its menu.
const rowMenu = async (name: string) => {
  const page = within(await row(name));
  fireEvent.keyDown(page.getByRole("button", { name: "Page menu" }), {
    key: "Enter",
  });
  return screen.findByRole("menu");
};

test("offers no copy of a file's page, whose copy would hold no file", async () => {
  show(
    fakeCowork([
      coworkNode("Plan", NodeType.NodePage),
      coworkNode("Scan.pdf", NodeType.NodeFile),
    ]),
  );
  const duplicate = () => screen.queryByRole("menuitem", { name: /Duplicate/ });
  await rowMenu("Scan.pdf");
  expect(duplicate()).toBeNull();
  fireEvent.keyDown(screen.getByRole("menu"), { key: "Escape" });
  await rowMenu("Plan");
  expect(duplicate()).not.toBeNull();
});

test("copies a page from its row and opens the copy", async () => {
  const space = fakeCowork([
    coworkNode("Plan", NodeType.NodePage, { body: "Ship it." }),
  ]);
  show(space);
  await rowMenu("Plan");
  fireEvent.click(screen.getByRole("menuitem", { name: /Duplicate/ }));
  await waitFor(() =>
    expect(screen.getByRole("textbox", { name: "Title" }).textContent).toBe(
      "Plan (copy)",
    ),
  );
  expect(await screen.findByText("Ship it.")).toBeTruthy();
});

test("a copy of the open page holds what was just typed", async () => {
  const space = fakeCowork([
    coworkNode("Monday", NodeType.NodePage, { body: "Agenda" }),
  ]);
  show(space)({ id: "n-Monday" });
  await screen.findByText("Agenda");
  const line = screen.getAllByRole("textbox", { name: "Text" }).at(-1)!;
  line.textContent = "Agenda and notes";
  fireEvent.input(line);
  // A copy of the open page is asked for by its keys, Ctrl+Alt+D.
  fireEvent.keyDown(document.body, {
    key: "d",
    code: "KeyD",
    ctrlKey: true,
    altKey: true,
  });

  await waitFor(() =>
    expect(screen.getByRole("textbox", { name: "Title" }).textContent).toBe(
      "Monday (copy)",
    ),
  );
  expect(await screen.findByText("Agenda and notes")).toBeTruthy();
});

test("a page saved as a template holds what was just typed", async () => {
  const space = fakeCowork([
    coworkNode("Monday", NodeType.NodePage, { body: "Agenda" }),
  ]);
  const save = vi.spyOn(space.pages, "saveTemplate");
  const change = vi.spyOn(space.pages, "change");
  show(space)({ id: "n-Monday" });
  await screen.findByText("Agenda");
  const line = screen.getAllByRole("textbox", { name: "Text" }).at(-1)!;
  line.textContent = "Agenda and notes";
  fireEvent.input(line);
  await more();
  fireEvent.click(
    await screen.findByRole("menuitem", { name: /Save as template/ }),
  );

  expect(await screen.findByText("Saved as a template")).toBeTruthy();
  expect(change).toHaveBeenCalled();
  expect(change.mock.invocationCallOrder[0]).toBeLessThan(
    save.mock.invocationCallOrder[0],
  );
});

test("opens on the pages changed last, its column holding the pages alone", async () => {
  show(sample());

  const main = await screen.findByRole("heading", { level: 1, name: "You" });
  expect(main).toBeTruthy();
  expect(await screen.findByRole("region", { name: "Earlier" })).toBeTruthy();
  expect(screen.queryByText("My schedule")).toBeNull();
  expect(await row("Readme")).toBeTruthy();
  const column = within(screen.getByRole("navigation", { name: "You" }));
  // The one + stands on the "Pages" title line.
  expect(column.getAllByRole("button", { name: "Make" })).toHaveLength(1);
  expect(column.queryByRole("button", { name: "Trash" })).toBeNull();
  expect(screen.queryByText("Stored on this PC")).toBeNull();
});

test("a page shows its lines, and a title written is kept", async () => {
  const space = sample();
  show(space);

  fireEvent.click(await row("Readme"));
  expect(await screen.findByText("There.")).toBeTruthy();
  const title = screen.getByRole("textbox", { name: "Title" });
  title.textContent = "Read me first";
  fireEvent.input(title);

  await waitFor(
    () =>
      expect(space.nodes.find((n) => n.id === "n-Readme")?.name).toBe(
        "Read me first",
      ),
    { timeout: 3000 },
  );
  expect(space.nodes.find((n) => n.id === "n-Readme")?.body).toBe(
    "# Hello\n\nThere.",
  );
});

test("a new page asked for is made at the top, its title holding the focus", async () => {
  const space = sample();
  const ask = show(space);
  await row("Readme");

  ask({ ask: "top" });

  await waitFor(() => expect(space.nodes).toHaveLength(5));
  const title = await screen.findByRole("textbox", { name: "Title" });
  await waitFor(() => expect(document.activeElement).toBe(title));
});

test("a room is made by its name from a page's command line", async () => {
  const space = sample();
  show(space);

  fireEvent.click(await row("Readme"));
  await screen.findByText("There.");
  slash("chat", /New chat room/);
  const dialog = within(await screen.findByRole("dialog"));
  expect(
    (dialog.getByRole("radio", { name: /^Chat room/ }) as HTMLInputElement)
      .checked,
  ).toBe(true);
  fireEvent.change(dialog.getByRole("textbox", { name: "Name" }), {
    target: { value: "Lobby" },
  });
  fireEvent.click(dialog.getByRole("button", { name: "Create" }));

  await waitFor(() =>
    expect(space.nodes.find((n) => n.name === "Lobby")?.type).toBe(
      NodeType.NodeChatRoom,
    ),
  );
  expect(await screen.findByRole("region", { name: "Lobby" })).toBeTruthy();
});

// This PC's store lets a folder alone hold what is made here, and an
// organization's lets a page hold it too.
test.each([
  ["this PC's", "pc", "Notes/Plan", "Notes/Sync"],
  ["this PC's", "pc", "Plan", "Sync"],
  ["an organization's", "server", "Notes/Plan", "Notes/Plan/Sync"],
] as const)(
  "a schedule asked for on %s page is placed where it can be and linked (%s, %s)",
  async (_, storage, page, made) => {
    const space = fakeCowork(
      [
        coworkNode("Notes", NodeType.NodeDrawer),
        coworkNode(page, NodeType.NodePage, { body: "Agenda" }),
      ],
      storage,
    );
    show(space);
    if (page.includes("/")) await unfold("Notes");
    fireEvent.click(await row("Plan"));
    await screen.findByText("Agenda");
    slash("schedule", /New schedule/);
    const dialog = within(await screen.findByRole("dialog"));
    fireEvent.change(dialog.getByRole("textbox", { name: "Name" }), {
      target: { value: "Sync" },
    });
    fireEvent.click(dialog.getByRole("button", { name: "Create" }));

    await waitFor(() => {
      const schedule = space.nodes.find((n) => n.name === "Sync");
      expect(schedule?.path).toBe(made);
      expect(space.nodes.find((n) => n.name === "Plan")?.body).toContain(
        linkTo("Sync", schedule?.id ?? ""),
      );
    });
  },
);

test("a canvas asked for by the app is made by its name", async () => {
  const space = sample();
  const ask = show(space);
  await row("Readme");

  ask({ ask: NodeType.NodeCanvas });
  const dialog = within(await screen.findByRole("dialog"));
  expect(
    (dialog.getByRole("radio", { name: /^Canvas/ }) as HTMLInputElement)
      .checked,
  ).toBe(true);
  fireEvent.change(dialog.getByRole("textbox", { name: "Name" }), {
    target: { value: "Sketch" },
  });
  fireEvent.click(dialog.getByRole("button", { name: "Create" }));

  await waitFor(() =>
    expect(space.nodes.find((n) => n.name === "Sketch")?.type).toBe(
      NodeType.NodeCanvas,
    ),
  );
});

test("pins from the page's menu, and lists the pinned pages", async () => {
  const space = sample();
  show(space);

  fireEvent.click(await row("Readme"));
  await screen.findByText("There.");
  await more();
  fireEvent.click(await screen.findByRole("menuitem", { name: /^Favorite/ }));

  expect(await screen.findByRole("region", { name: "Favorites" })).toBeTruthy();
  expect(space.pinned).toEqual(["n-Readme"]);
  await more();
  fireEvent.click(
    await screen.findByRole("menuitem", { name: /Remove from favorites/ }),
  );
  await waitFor(() =>
    expect(screen.queryByRole("region", { name: "Favorites" })).toBeNull(),
  );
});

test("moves the open page to the trash from its row, saying what went with it", async () => {
  const space = fakeCowork([
    coworkNode("Readme", NodeType.NodePage, { body: "There." }),
    coworkNode("Readme/Inside", NodeType.NodePage),
  ]);
  show(space);

  fireEvent.click(await row("Readme"));
  await screen.findByText("There.");
  fireEvent.keyDown(await row("Readme"), { key: "ContextMenu" });
  fireEvent.click(
    await screen.findByRole("menuitem", { name: /Move to trash/ }),
  );

  expect(
    await screen.findByText("Moved “Readme” and 1 page inside it to trash."),
  ).toBeTruthy();
  await waitFor(() => expect(screen.queryByText("There.")).toBeNull());
});

test("moves a page to the trash, restores it, and deletes one for good once asked", async () => {
  const space = sample();
  const ask = show(space);

  fireEvent.click(await row("Readme"));
  await screen.findByText("There.");
  await more();
  fireEvent.click(
    await screen.findByRole("menuitem", { name: /Move to trash/ }),
  );
  await waitFor(() =>
    expect(
      within(screen.getByRole("tree")).queryByRole("treeitem", {
        name: /^Readme/,
      }),
    ).toBeNull(),
  );

  ask({ ask: "trash" });
  fireEvent.click(await screen.findByRole("button", { name: "Restore" }));
  expect(await screen.findByText("The trash is empty")).toBeTruthy();
  expect(await row("Readme")).toBeTruthy();

  await space.pages.trash("n-Standup");
  fireEvent.click(await row("Readme"));
  ask({ ask: "trash" });
  fireEvent.click(
    await screen.findByRole("button", { name: "Delete for good" }),
  );
  const asked = within(await screen.findByRole("alertdialog"));
  expect(asked.getByText("Delete Standup for good?")).toBeTruthy();
  fireEvent.click(asked.getByRole("button", { name: "Delete for good" }));
  await waitFor(() =>
    expect(space.nodes.some((n) => n.id === "n-Standup")).toBe(false),
  );
});

test("says in one line each what is wrong with the person's own Cowork", async () => {
  const space = sample();
  space.pages.notices = async () => ({ locked: "", damaged: "2 files" });
  show(space);

  expect(
    await screen.findByText("Some notes could not be opened: 2 files"),
  ).toBeTruthy();
});

test("a locked Cowork says so, takes no writing and asks the keyring again", async () => {
  const space = sample();
  let locked = "cowork.locked";
  let asked = 0;
  space.pages.notices = async () => ({ locked, damaged: "" });
  space.pages.unlock = async () => {
    asked += 1;
    locked = "";
  };
  show(space);

  const unlock = await screen.findByRole("button", { name: "Unlock keyring" });
  expect(
    screen.getByText("Unlock this PC's keyring to use your Cowork."),
  ).toBeTruthy();
  expect(screen.queryByRole("tree")).toBeNull();

  fireEvent.click(unlock);
  expect(await screen.findByRole("tree")).toBeTruthy();
  expect(asked).toBe(1);
  expect(screen.queryByRole("button", { name: "Unlock keyring" })).toBeNull();
});

test("a Cowork opened while its keyring was unlocked elsewhere is drawn", async () => {
  const space = sample();
  let locked = "cowork.locked";
  let changed: (() => void) | undefined;
  let reads = 0;
  space.pages.notices = async () => {
    reads += 1;
    return { locked, damaged: "" };
  };
  space.pages.watch = (_, told) => {
    changed = told;
    return () => {};
  };
  show(space);
  await screen.findByRole("button", { name: "Unlock keyring" });
  // Listening, and the read made on starting to has been asked.
  await waitFor(() => expect(reads).toBe(2));

  locked = "";
  act(() => changed!());

  expect(await screen.findByRole("tree")).toBeTruthy();
});

test("a keyring unlocked before anything listens is not missed", async () => {
  const space = sample();
  let asked = 0;
  space.pages.notices = async () => ({
    locked: asked++ === 0 ? "cowork.locked" : "",
    damaged: "",
  });
  space.pages.watch = () => () => {};
  show(space);

  expect(await screen.findByRole("tree")).toBeTruthy();
});

test("an unlock the keyring refuses is said in the person's words", async () => {
  const space = sample();
  space.pages.notices = async () => ({ locked: "cowork.locked", damaged: "" });
  space.pages.unlock = async () => {
    throw new Error("the keyring of this PC gives no key", {
      cause: { code: "cowork.locked", status: 0 },
    });
  };
  show(space);

  fireEvent.click(
    await screen.findByRole("button", { name: "Unlock keyring" }),
  );

  expect(await screen.findByText(/The keyring did not open/)).toBeTruthy();
  expect(screen.queryByText(/gives no key/)).toBeNull();
});

test("the Cowork is in Korean", async () => {
  localStorage.setItem("garam-desktop:language", "ko");
  render(
    <LanguageProvider
      core={{ language: async () => "ko", setLanguage: async () => "ko" }}
    >
      <Cowork
        openLink={openLink}
        core={{ coworkSpace: () => sample() }}
        space=""
        title="나"
      />
    </LanguageProvider>,
  );

  expect(await screen.findByRole("region", { name: "이전" })).toBeTruthy();
});

test("a canvas, as a document drawn on this PC became, is drawn and not shown as text", async () => {
  show(
    fakeCowork([
      coworkNode("Sketch", NodeType.NodeCanvas, { body: "not a canvas" }),
    ]),
  );

  fireEvent.click(await row("Sketch"));
  expect(await screen.findByText("This canvas can’t be read.")).toBeTruthy();
  expect(screen.getByText("not a canvas").tagName).toBe("PRE");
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

// Opens one of an item's selects and takes an option of it.
const choose = async (label: string, option: string) => {
  fireEvent.keyDown(await screen.findByLabelText(label), { key: "Enter" });
  fireEvent.click(await screen.findByRole("option", { name: option }));
};

test("a to-do's due date is picked from a month in the app's language", async () => {
  const space = agendaSample();
  show(space);

  await unfold("Work");
  fireEvent.click(await row("Ship"));
  const due = () => screen.getByLabelText("Due");
  fireEvent.click(await screen.findByLabelText("Due"));
  fireEvent.click(screen.getByRole("button", { name: "Next month" }));
  const day = screen
    .getAllByRole("button", { pressed: false })
    .filter((one) => /day, .* 15, /.test(one.getAttribute("aria-label") ?? ""));
  fireEvent.click(day[0]!);
  expect(due().textContent).toMatch(/15, \d{4}/);
  button("Save");
  await waitFor(() =>
    expect(space.nodes.find((n) => n.name === "Ship")?.todo?.due).toMatch(
      /^\d{4}-\d{2}-15$/,
    ),
  );
  fireEvent.click(due());
  fireEvent.click(screen.getByRole("button", { name: "Clear due date" }));
  expect(due().textContent).toBe("No due date");
});

test("a to-do given to a bot keeps the bot accountable, shows its runs and is marked done", async () => {
  const space = agendaSample();
  show(space);

  await unfold("Work");
  fireEvent.click(await row("Ship"));
  expect(await screen.findByText("No bot has run it yet")).toBeTruthy();
  const fields = () =>
    within(screen.getByLabelText("Assignee").closest("form")!);
  await choose("Assignee", "Loa");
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
    await fields().findByText("Saved"),
    "a save says it was saved",
  ).toBeTruthy();
  await choose("Assignee", "Unassigned");
  expect(fields().queryByText("Saved"), "a change takes it back").toBeNull();
  await choose("Assignee", "Loa");

  fireEvent.click(await screen.findByRole("button", { name: "Mark done" }));
  await waitFor(() =>
    expect(space.nodes.find((n) => n.name === "Ship")?.todo?.status).toBe(
      TodoStatus.TodoDone,
    ),
  );

  fireEvent.click(await row("Review"));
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

  await unfold("Work");
  fireEvent.click(await row("Ship"));
  await choose("Assignee", "Loa");
  button("Save");

  expect((await screen.findByRole("alert")).textContent).toContain(
    "make your change again",
  );
  await waitFor(() =>
    expect(screen.getByLabelText("Status").textContent).toBe("Waiting"),
  );
  await choose("Assignee", "Loa");
  button("Save");
  await waitFor(() =>
    expect(space.nodes.find((n) => n.name === "Ship")?.todo?.assignee).toBe(
      "loa",
    ),
  );
});

test("leaving the account drops what was typed there and not sent", () => {
  const forget = vi.fn(() => Promise.resolve());

  dropCowork({
    coworkSpace: () => fakeCowork([]),
    tasks: { ...taskCalls, forgetUnsent: forget },
  });

  expect(forgetUnsent).toHaveBeenCalled();
  expect(forget).toHaveBeenCalled();
});

test("a schedule's attendees and room are changed on its screen", async () => {
  const space = fakeCowork([
    coworkNode("Lobby", NodeType.NodeChatRoom),
    coworkNode("Sync", NodeType.NodeSchedule),
  ]);
  show(space);

  fireEvent.click(await row("Sync"));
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

test("a page with nothing inside shows no view until one is put on it or a page is made in it", async () => {
  const space = fakeCowork([
    coworkNode("Notes", NodeType.NodePage),
    coworkNode("Plans", NodeType.NodePage),
    coworkNode("Plans/First", NodeType.NodePage),
  ]);
  show(space);

  fireEvent.click(await row("Notes"));
  await screen.findByRole("textbox", { name: "Title" });
  expect(screen.queryByRole("tab", { name: "Table" })).toBeNull();
  fireEvent.keyDown(window, { code: "Digit2", ctrlKey: true, altKey: true });
  expect(await screen.findByRole("tab", { name: "Table" })).toBeTruthy();

  fireEvent.click(await row("Plans"));
  expect(await screen.findByRole("tab", { name: "List" })).toBeTruthy();
});

test("a room and a canvas have their own icons in the tree", async () => {
  show(
    fakeCowork([
      coworkNode("Notes", NodeType.NodePage),
      coworkNode("Lobby", NodeType.NodeChatRoom),
      coworkNode("Sketch", NodeType.NodeCanvas),
    ]),
  );
  const icon = async (name: string) =>
    (await row(name)).querySelector("svg.lucide:not(.lucide-chevron-right)")
      ?.classList;
  expect(await icon("Notes")).toContain("lucide-file-text");
  expect(await icon("Lobby")).toContain("lucide-messages-square");
  expect(await icon("Sketch")).toContain("lucide-pen-tool");
});

test("a personal page is shared and exported (screen 09)", async () => {
  const space = sample();
  show(space);

  fireEvent.click(await row("Readme"));
  await screen.findByRole("textbox", { name: "Title" });
  expect(screen.queryByRole("button", { name: "Publish" })).toBeNull();

  // Nobody else reaches a page of one's own until it is shared, and a
  // page with nothing inside draws no collection.
  expect(
    (await screen.findByRole("button", { name: /^Share/ })).textContent,
  ).toContain("Only you");
  expect(screen.queryByRole("button", { name: "Table" })).toBeNull();
  expect(screen.queryByRole("columnheader")).toBeNull();

  fireEvent.click(await screen.findByRole("button", { name: /^Share/ }));
  const dialog = within(await screen.findByRole("dialog"));
  expect(
    dialog.getByText(/copy of this page is kept on garam.sh/),
  ).toBeTruthy();
  fireEvent.change(dialog.getByLabelText("Add people, bots or teams"), {
    target: { value: "Bob" },
  });
  fireEvent.click(dialog.getByRole("button", { name: /Bob/ }));
  await waitFor(() =>
    expect(space.sharings.get("n-Readme")?.shares).toMatchObject([
      { recipient: "grn:acme/iam/user/bob", role: "edit" },
    ]),
  );
  fireEvent.keyDown(screen.getByRole("dialog"), { key: "Escape" });
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());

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
    fireEvent.click(screen.getByRole("button", { name: /^Share/ }));
    fireEvent.click(await screen.findByRole("button", { name: "Export" }));
    fireEvent.click(
      await screen.findByRole("button", { name: "Markdown (.md)" }),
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

  fireEvent.click(await row("Plan"));
  await screen.findByRole("textbox", { name: "Title" });
  const published = async (name: RegExp) => {
    fireEvent.click(screen.getByRole("button", { name: /^Share/ }));
    fireEvent.click(await screen.findByRole("button", { name }));
  };
  await published(/^Publish(?!ed)/);
  let dialog = within(await screen.findByRole("dialog"));
  fireEvent.click(dialog.getByRole("button", { name: "Publish" }));
  expect(
    ((await dialog.findByLabelText("Public link")) as HTMLInputElement).value,
  ).toBe("https://garam.example/p/token-n-Plan");
  fireEvent.click(dialog.getByRole("button", { name: "Done" }));
  await published(/^Published/);
  dialog = within(await screen.findByRole("dialog"));
  fireEvent.click(dialog.getByRole("button", { name: "Unpublish" }));
  await waitFor(() =>
    expect(space.sharings.get("n-Plan")?.publicLink).toBeUndefined(),
  );
  fireEvent.click(dialog.getByRole("button", { name: "Done" }));
});

test("a personal page is asked of a bot, and a schedule has no ask", async () => {
  const space = sample();
  show(space);

  fireEvent.click(await row("Standup"));
  await screen.findByRole("textbox", { name: "Title" });
  command("ask");
  expect(screen.queryByRole("option", { name: /Ask a bot/ })).toBeNull();

  fireEvent.click(await row("Readme"));
  await screen.findByText("There.");
  slash("ask", /Ask a bot/);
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

  fireEvent.click(await row("Plan"));
  await screen.findByText("Ship it.");
  slash("ask", /Ask a bot/);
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

test("a page of one's own has no organization line in its sharing", async () => {
  show(sample());
  fireEvent.click(await row("Readme"));
  fireEvent.click(await screen.findByRole("button", { name: /^Share/ }));

  const dialog = within(await screen.findByRole("dialog"));
  expect(dialog.queryByText(/organization.s default role/)).toBeNull();
});

test("an organization's page says the role its members have", async () => {
  show(
    fakeCowork([coworkNode("Readme", NodeType.NodePage)], "server"),
    "Acme",
    "o1",
  );
  fireEvent.click(await row("Readme"));
  fireEvent.click(await screen.findByRole("button", { name: /^Share/ }));

  const dialog = within(await screen.findByRole("dialog"));
  expect(dialog.getByText(/organization.s default role/)).toBeTruthy();
});

test("a view looked at is the person's own until it is made the page's", async () => {
  const space = sample();
  const sheet = async () => (await space.pages.get("n-Tasks")).sheet;
  show(space);
  fireEvent.click(await row("Tasks"));

  fireEvent.click(await screen.findByRole("tab", { name: "Board" }));
  expect(space.nodes.find((n) => n.id === "n-Tasks")?.version).toBe(1);

  fireEvent.keyDown(
    within(screen.getByRole("region", { name: "Board" })).getAllByRole(
      "button",
      { name: "More" },
    )[0],
    { key: "Enter" },
  );
  fireEvent.click(
    await screen.findByRole("menuitem", {
      name: "Open the page with this view",
    }),
  );

  await waitFor(async () =>
    expect((await sheet()).views?.[0]?.layout).toBe("board"),
  );
});

test("a list made a folder's view is written on its sheet, over the one there", async () => {
  const { space, folder } = await withFolder(coworkNode("Readme"));
  space.nodes.push(coworkNode("Papers/Zoo"));
  const views = async () =>
    (await space.pages.get(folder)).sheet.views?.map((v) => String(v.layout));
  show(space);
  fireEvent.click(await row("Papers"));
  const otherViews = async () =>
    fireEvent.keyDown(
      await screen.findByRole("button", { name: "Other views" }),
      { key: "Enter" },
    );
  const makeDefault = async (view: string) => {
    if (view === "List")
      fireEvent.click(await screen.findByRole("button", { name: "List" }));
    else {
      await otherViews();
      fireEvent.click(await screen.findByRole("menuitem", { name: view }));
    }
    await otherViews();
    fireEvent.click(
      await screen.findByRole("menuitem", {
        name: "Open the page with this view",
      }),
    );
  };

  await makeDefault("Board");
  await waitFor(async () => expect((await views())?.[0]).toBe("board"));
  await makeDefault("List");

  await waitFor(async () => expect((await views())?.[0]).toBe("list"));
});

// Past the pause that typing waits for before it is sent.
const SENT = { timeout: 3000 };

const retitle = async (to: string) => {
  const title = await screen.findByRole("textbox", { name: "Title" });
  title.textContent = to;
  fireEvent.input(title);
};

test("what could not be saved is there on coming back, and is written once it can be", async () => {
  const space = sample();
  const written = space.pages.change;
  space.pages.change = async () => {
    throw new TypeError("offline");
  };
  const core = { coworkSpace: () => space };
  const screenDown = render(
    <Cowork openLink={openLink} core={core} space="" title="You" />,
  );
  fireEvent.click(await row("Readme"));
  await retitle("Kept words");
  expect(
    await screen.findByText(
      "Not saved: the server cannot be reached",
      {},
      SENT,
    ),
  ).toBeTruthy();

  // Another menu or space takes the screen down without asking.
  screenDown.unmount();
  render(<Cowork openLink={openLink} core={core} space="" title="You" />);

  expect(
    (await screen.findByRole("textbox", { name: "Title" })).textContent,
  ).toBe("Kept words");
  space.pages.change = written;
  await expect(keepCowork(core, undefined)).resolves.toBe(true);
  expect(space.nodes.find((n) => n.id === "n-Readme")?.name).toBe("Kept words");
});

test("closing the app writes what is unsaved, and asks where it cannot", async () => {
  const space = sample();
  const written = space.pages.change;
  space.pages.change = async () => {
    throw new TypeError("offline");
  };
  let ask = (_: boolean) => {};
  const close = vi.fn(async () => {});
  const closingStay = vi.fn(async () => {});
  const core = stubCore({
    coworkSpace: () => space,
    onClosing: (to) => {
      ask = to;
      return () => {};
    },
    close,
    closingStay,
  });
  render(
    <>
      <Cowork openLink={openLink} core={core} space="" title="You" />
      <CloseGuard core={core} />
    </>,
  );
  fireEvent.click(await row("Readme"));
  await retitle("Unsent");
  await screen.findByText("Not saved: the server cannot be reached", {}, SENT);

  act(() => ask(false));
  const dialog = within(await screen.findByRole("alertdialog"));
  fireEvent.click(dialog.getByRole("button", { name: "Stay" }));
  expect(closingStay).toHaveBeenCalled();
  expect(close).not.toHaveBeenCalled();

  space.pages.change = written;
  act(() => ask(false));
  await waitFor(() => expect(close).toHaveBeenCalled());
  expect(space.nodes.find((n) => n.id === "n-Readme")?.name).toBe("Unsent");
});

test("a Mac's core is told of writing that is held, with the cursor on nothing", async () => {
  const space = sample();
  const written = space.pages.change;
  space.pages.change = async () => {
    throw new TypeError("offline");
  };
  const closingUnwritten = vi.fn(async (_: number, __: boolean) => {});
  const core = stubCore({
    coworkSpace: () => space,
    onClosing: (_, listening) => {
      listening?.();
      return () => {};
    },
    closingUnwritten,
  });
  const told = () => closingUnwritten.mock.lastCall?.[1];
  render(
    <PlatformContext value={{ ...LINUX, os: "darwin" }}>
      <Cowork openLink={openLink} core={core} space="" title="You" />
      <CloseGuard core={core} />
    </PlatformContext>,
  );
  fireEvent.click(await row("Readme"));
  await retitle("Unsent");
  await screen.findByText("Not saved: the server cannot be reached", {}, SENT);
  act(() => (document.activeElement as HTMLElement).blur());
  expect(told()).toBe(true);

  space.pages.change = written;
  await act(async () => {
    await keepCowork(core, undefined);
  });
  await waitFor(() => expect(told()).toBe(false));
});

// The core's store of unsaved writing, in memory.
function writings(keeping: "kept" | "off") {
  const records = new Map<string, Writing>();
  const calls = {
    KeepWriting: async (_: string, __: string, w: Writing) => {
      if (keeping === "kept") records.set(w.id, w);
      return keeping;
    },
    DropWriting: async (_: string, __: string, id: string) => {
      records.delete(id);
    },
    Writings: async () => [...records.values()],
    WritingPages: async () =>
      [...records.values()].map((w) => ({ page: w.page, at: 0 })),
    DiscardWriting: async (_: string, __: string, page: string) => {
      for (const w of records.values())
        if (w.page === page) records.delete(w.id);
    },
    WritingAccess: async () => {},
  } as unknown as WritingCalls;
  return { records, calls };
}

// Closes the app over a page that cannot be written.
async function closeUnwritable(keeping: "kept" | "off") {
  const space = sample();
  space.pages.change = async () => {
    throw new TypeError("offline");
  };
  const store = writings(keeping);
  let ask = (_: boolean) => {};
  const close = vi.fn(async () => {});
  const core = stubCore({
    coworkSpace: () => space,
    writings: store.calls,
    onClosing: (to) => {
      ask = to;
      return () => {};
    },
    close,
  });
  const shown = render(
    <>
      <Cowork openLink={openLink} core={core} space="" title="You" />
      <CloseGuard core={core} />
    </>,
  );
  fireEvent.click(await row("Readme"));
  await retitle("Unsent");
  await screen.findByText(/^Not saved/, {}, SENT);
  act(() => ask(false));
  return { close, store, core, shown };
}

test("closing leaves what it cannot write in the store, and asks nothing", async () => {
  const { close, store } = await closeUnwritable("kept");

  await waitFor(() => expect(close).toHaveBeenCalled());
  expect(screen.queryByRole("alertdialog")).toBeNull();
  expect([...store.records.values()][0]?.draft).toMatchObject({
    title: { text: "Unsent" },
  });
});

test("closing asks where the store does not take what cannot be written", async () => {
  const { close } = await closeUnwritable("off");

  expect(await screen.findByRole("alertdialog")).toBeTruthy();
  expect(close).not.toHaveBeenCalled();
});

// Closes the app over an organization's page that cannot be written
// while nobody can say who is signed in.
async function closeOffline(keeping: "kept" | "off") {
  const space = sample();
  space.pages.change = async () => {
    throw new TypeError("offline");
  };
  const store = writings(keeping);
  let ask = (_: boolean) => {};
  const close = vi.fn(async () => {});
  const core = stubCore({
    coworkSpace: () => space,
    writings: store.calls,
    me: async () => {
      throw new TypeError("offline");
    },
    onClosing: (to) => {
      ask = to;
      return () => {};
    },
    close,
  });
  render(
    <>
      <Cowork
        openLink={openLink}
        core={core}
        space="acme"
        title="Acme"
        account="alice"
      />
      <CloseGuard core={core} />
    </>,
  );
  fireEvent.click(await row("Readme"));
  await retitle("Unsent");
  await screen.findByText(/^Not saved/, {}, SENT);
  act(() => ask(false));
  return { close, store };
}

test("closing offline leaves an organization's writing in the store", async () => {
  const { close, store } = await closeOffline("kept");

  await waitFor(() => expect(close).toHaveBeenCalled());
  expect([...store.records.values()][0]?.draft).toMatchObject({
    title: { text: "Unsent" },
  });
});

test("closing offline asks where an organization's writing is not taken", async () => {
  const { close } = await closeOffline("off");

  expect(await screen.findByRole("alertdialog")).toBeTruthy();
  expect(close).not.toHaveBeenCalled();
});

test("the home lists the pages with unsaved writing, and discards one", async () => {
  const space = sample();
  const store = writings("kept");
  store.records.set("r1", {
    id: "r1",
    page: "n-Readme",
    version: 1,
    draft: { title: { text: "Kept", read: "x" }, runs: [] },
  });
  const core = { coworkSpace: () => space, writings: store.calls };
  render(<Cowork openLink={openLink} core={core} space="" title="You" />);

  const list = within(
    await screen.findByRole("region", { name: "Unsaved writing" }),
  );
  fireEvent.click(list.getByRole("button", { name: "Discard" }));

  await waitFor(() => expect(store.records.size).toBe(0));
  await waitFor(() =>
    expect(
      screen.queryByRole("region", { name: "Unsaved writing" }),
    ).toBeNull(),
  );
});

test("a conflict left undecided is still there on coming back", async () => {
  const space = sample();
  const core = { coworkSpace: () => space };
  const screenDown = render(
    <Cowork openLink={openLink} core={core} space="" title="You" />,
  );
  fireEvent.click(await row("Readme"));
  await screen.findByText("There.");
  // Another writer changes the same title first.
  const at = space.nodes.findIndex((n) => n.id === "n-Readme");
  const theirs = space.nodes[at];
  space.nodes[at] = { ...theirs, name: "Theirs", version: theirs.version + 1 };
  await retitle("Mine");
  fireEvent.click(await screen.findByRole("button", { name: "Save again" }));
  await screen.findByRole("button", { name: "Keep mine" });

  screenDown.unmount();
  render(<Cowork openLink={openLink} core={core} space="" title="You" />);

  fireEvent.click(await screen.findByRole("button", { name: "Keep mine" }));
  await waitFor(() =>
    expect(space.nodes.find((n) => n.id === "n-Readme")?.name).toBe("Mine"),
  );
});

test("an organization's refusal says so, and keeps the words", async () => {
  const space = fakeCowork([coworkNode("Readme", NodeType.NodePage)], "server");
  space.pages.change = async () => {
    throw new Error("refused", { cause: { status: 403 } });
  };
  show(space, "Acme", "o1");
  fireEvent.click(await row("Readme"));
  await retitle("Not allowed");

  expect(
    await screen.findByText("Not saved: you may not edit this page"),
  ).toBeTruthy();
  expect(screen.getByRole("textbox", { name: "Title" }).textContent).toBe(
    "Not allowed",
  );
});

test("a page one may only read takes no writing", async () => {
  const space = fakeCowork(
    [coworkNode("Readme", NodeType.NodePage, { body: "There." })],
    "server",
  );
  const { get, list } = space.pages;
  space.pages.get = async (id) => ({ ...(await get(id)), role: "view" });
  space.pages.list = async (trashed) => {
    const read = await list(trashed);
    return { ...read, pages: read.pages.map((p) => ({ ...p, role: "view" })) };
  };
  show(space, "Acme", "o1");
  fireEvent.click(await row("Readme"));
  await screen.findByText("There.");

  expect(
    screen
      .getByRole("textbox", { name: "Title" })
      .getAttribute("contenteditable"),
  ).toBe("false");
});

test("a page one may only read is asked of a bot from its ⋯", async () => {
  const space = fakeCowork(
    [coworkNode("Readme", NodeType.NodePage, { body: "There." })],
    "server",
  );
  const { get, list } = space.pages;
  space.pages.get = async (id) => ({ ...(await get(id)), role: "view" });
  space.pages.list = async (trashed) => {
    const read = await list(trashed);
    return { ...read, pages: read.pages.map((p) => ({ ...p, role: "view" })) };
  };
  show(space, "Acme", "o1");
  fireEvent.click(await row("Readme"));
  await screen.findByText("There.");

  await more();
  fireEvent.click(await screen.findByRole("menuitem", { name: /^Ask a bot/ }));
  const dialog = within(await screen.findByRole("dialog"));
  await dialog.findByRole("option", { name: "Loa" });
  fireEvent.change(dialog.getByLabelText("Bot"), { target: { value: "loa" } });
  fireEvent.change(dialog.getByLabelText("Question"), {
    target: { value: "What does it say?" },
  });
  fireEvent.click(dialog.getByRole("button", { name: "Send" }));

  expect(await screen.findByText("Sent to Loa.")).toBeTruthy();
  expect(space.asked).toEqual([
    { bot: "loa", id: "n-Readme", question: "What does it say?" },
  ]);
});

test("a page one may edit keeps the ask in its / menu, not its ⋯", async () => {
  show(sample());
  fireEvent.click(await row("Readme"));
  await screen.findByText("There.");

  await more();
  await screen.findByRole("menuitem", { name: /^Version history/ });
  expect(screen.queryByRole("menuitem", { name: /^Ask a bot/ })).toBeNull();
});

test("a row handed to a bot in its properties opens the ask", async () => {
  const space = fakeCowork([
    coworkNode("Plans", NodeType.NodeDrawer),
    coworkNode("Plans/Launch", NodeType.NodePage),
  ]);
  await space.pages.setSheet(
    "n-Plans",
    {
      properties: [{ id: "who", name: "Who", kind: "person", options: null }],
      views: null,
    } as unknown as Parameters<CoworkSpace["pages"]["setSheet"]>[1],
    1,
  );
  await space.pages.setValues("n-Plans/Launch", { who: "owner" });
  show(space);
  await unfold("Plans");
  fireEvent.click(await row("Launch"));
  await screen.findByRole("textbox", { name: "Title" });

  const who = await waitFor(() => {
    const cell = document.querySelector('[data-prop="who"] button');
    expect(cell).toBeTruthy();
    return cell!;
  });
  fireEvent.keyDown(who, { key: "Enter" });
  fireEvent.click(await screen.findByRole("menuitem", { name: /Loa/ }));

  expect(
    within(await screen.findByRole("dialog")).getByLabelText("Question"),
  ).toBeTruthy();
});

test("a link in a page opens in the browser, and only a web or mail one", async () => {
  const space = fakeCowork([
    coworkNode("Readme", NodeType.NodePage, {
      body: "[site](https://garam.sh/a) [mail](mailto:a@garam.sh) [near](other/page)",
    }),
  ]);
  show(space);
  fireEvent.click(await row("Readme"));

  fireEvent.click(await screen.findByText("site"));
  fireEvent.click(screen.getByText("mail"), { ctrlKey: true });
  // An address of no scheme stays words, with nothing to click.
  fireEvent.click(screen.getByText(/near/));

  expect(openLink.mock.calls).toEqual([
    ["https://garam.sh/a"],
    ["mailto:a@garam.sh"],
  ]);
});

// The table's scrolling row measures itself, which jsdom cannot.
const measured = () =>
  vi.stubGlobal(
    "ResizeObserver",
    class {
      observe() {}
      unobserve() {}
      disconnect() {}
    },
  );
const newPage = async () => {
  measured();
  const space = sample();
  const ask = show(space);
  await row("Tasks");
  ask({ ask: "top" });
  await waitFor(() => expect(space.nodes).toHaveLength(5));
  const id = space.nodes.at(-1)!.id;
  return { space, id, made: () => space.pages.get(id) };
};
const columns = () =>
  screen.queryAllByRole("columnheader").map((c) => c.textContent);
const start = async (name: string) => {
  // The to-do stands behind "See all".
  if (name === "To-do")
    fireEvent.click(await screen.findByRole("button", { name: "See all" }));
  fireEvent.click(await screen.findByRole("button", { name }));
};
const takeBack = () =>
  fireEvent.keyDown(document.body, { code: "KeyZ", ctrlKey: true });

test("a template whose view cannot be written stays offered and says why", async () => {
  const { space, made } = await newPage();
  const setSheet = vi
    .spyOn(space.pages, "setSheet")
    .mockRejectedValueOnce(new Error("The disk is full."));

  await start("Project");
  expect(
    await screen.findByText(/The template was not applied: .*disk is full/),
  ).toBeTruthy();
  expect((await made()).body).toBe("");

  await start("Project");
  await waitFor(async () => expect((await made()).body).toContain("## Goals"));
  expect(setSheet).toHaveBeenCalledTimes(2);
});

test("Ctrl+Z leaves views another writer changed, and a built-in column is not moved", async () => {
  const { space, id, made } = await newPage();
  await start("To-do");
  await waitFor(() => expect(columns().join(" ")).toMatch(/Status/));

  const setSheet = vi.spyOn(space.pages, "setSheet");
  const [, status, , due] = screen.getAllByRole("columnheader");
  expect(due.getAttribute("draggable")).toBe("false");
  fireEvent.dragStart(due);
  fireEvent.dragOver(status);
  expect(status.className).not.toContain("shadow-");
  fireEvent.drop(status);
  expect(setSheet).not.toHaveBeenCalled();

  // Another writer adds a view, of which this screen has not heard.
  const before = await made();
  const views = [
    ...(before.sheet.views ?? []),
    { id: "theirs", name: "Theirs", layout: "board" },
  ] as NonNullable<typeof before.sheet.views>;
  await space.pages.setSheet(id, { ...before.sheet, views }, before.version);
  setSheet.mockClear();

  takeBack();
  await act(() => new Promise((done) => setTimeout(done, 50)));
  expect(setSheet).not.toHaveBeenCalled();
  expect((await made()).sheet.views?.map((v) => v.id)).toContain("theirs");
});

test("a new page starts from a built-in template, which Ctrl+Z takes back", async () => {
  const { made } = await newPage();

  await start("To-do");
  await waitFor(async () => {
    const page = await made();
    expect(page.title).toBe("To-do");
    expect(page.sheet.views?.[0]).toMatchObject({
      id: "shown",
      layout: "table",
    });
  });
  // The pages inside are listed by the built-in properties.
  await waitFor(() =>
    expect(columns().join(" ")).toMatch(/Status.*Assignee.*Due/),
  );

  takeBack();
  await waitFor(async () => {
    const page = await made();
    expect(page.title).toBe("");
    expect(page.sheet.views?.[0]?.id).toBe("table");
  });
  expect(columns()).toEqual([]);
  expect(screen.getByRole("button", { name: "Project" })).toBeTruthy();
});
test("a project opens its pages as a board by status", async () => {
  const { made } = await newPage();

  await start("Project");

  await waitFor(async () => {
    const page = await made();
    expect(page.body).toContain("## Goals");
    expect(page.sheet.views?.[0]).toMatchObject({
      id: "shown",
      layout: "board",
      groupBy: "status",
    });
  });
});
test("a materials folder marks the page, which Ctrl+Z takes back", async () => {
  const { made } = await newPage();

  await start("Materials folder");

  await waitFor(async () => {
    const page = await made();
    expect(page.sheet.folder).toBe(true);
    expect(page.title).toBe("Materials folder");
  });
  takeBack();
  await waitFor(async () => {
    const page = await made();
    expect(page.sheet.folder).toBeFalsy();
    expect(page.title).toBe("");
  });
});
test("the built-in templates are named in the person's language", async () => {
  localStorage.setItem("garam-desktop:language", "ko");
  const screenOf = (opening?: CoworkOpening) => (
    <LanguageProvider
      core={{ language: async () => "ko", setLanguage: async () => "ko" }}
    >
      <Cowork
        openLink={openLink}
        account="grn:user:sam"
        core={{ coworkSpace: () => sample() }}
        space=""
        title="You"
        opening={opening}
      />
    </LanguageProvider>
  );
  const { rerender } = render(screenOf());
  await row("Readme");
  rerender(screenOf({ ask: "top" }));
  expect(await screen.findByText("기본 템플릿")).toBeTruthy();
  for (const name of ["회의록", "프로젝트", "자료 폴더", "주간 보고"])
    expect(screen.getByRole("button", { name })).toBeTruthy();
  localStorage.removeItem("garam-desktop:language");
});

test("the share dialog's link box publishes an organization's page and takes it back", async () => {
  const space = fakeCowork(
    [coworkNode("Plan", NodeType.NodePage, { body: "Ship it." })],
    "server",
  );
  show(space, "Acme", "acme");

  fireEvent.click(await row("Plan"));
  await screen.findByRole("textbox", { name: "Title" });
  fireEvent.click(await screen.findByRole("button", { name: /^Share/ }));
  const box = () =>
    within(screen.getByRole("dialog")).getByRole<HTMLInputElement>("checkbox", {
      name: /link/i,
    });
  fireEvent.click(box());
  await waitFor(() => expect(box().checked).toBe(true));
  expect(space.sharings.get("n-Plan")?.publicLink).toBeTruthy();
  fireEvent.click(box());
  await waitFor(() => expect(box().checked).toBe(false));
  expect(space.sharings.get("n-Plan")?.publicLink).toBeUndefined();
});

// The files a space keeps, as a drop reaches it: what was started is
// recorded, and a finished file becomes a page of its folder.
const dropped = (space: ReturnType<typeof fakeCowork>) => {
  const started: { name: string; parent: string }[] = [];
  const files = {
    keepReply: async () => {},
    readReply: async () => "",
    dropReply: async () => {},
    room: async () => ({
      usable: true,
      fileLimit: 1 << 20,
      left: 1 << 20,
      returning: 0,
    }),
    listChildren: async (parent: string) =>
      (await space.pages.list(false)).pages
        .filter((p) => p.parent === parent)
        .map((p) => p.id),
    movePage: async () => {},
    startUpload: async ({ name, size, target }) => {
      started.push({ name, parent: (target as { parent: string }).parent });
      return { id: name, size, partSize: size, parts: [] };
    },
    putPart: async () => {},
    finishUpload: async (name: string) => {
      const { parent } = started.find((s) => s.name === name)!;
      const folder = space.nodes.find((n) => n.id === parent)!;
      const made = coworkNode(`${folder.path}/${name}`, NodeType.NodeFile);
      space.nodes.push(made);
      return {
        page: made.id,
        name,
        type: "application/pdf",
        size: 0,
        version: 1,
      };
    },
  } as Partial<FilePort> as FilePort;
  return { files, started };
};

// A space with a folder made through the pages' own door, so that it
// carries the mark the core would give it.
const withFolder = async (...nodes: ReturnType<typeof coworkNode>[]) => {
  const space = fakeCowork(nodes);
  const folder = await space.pages.createFolder("", nodes.at(-1)?.id ?? "");
  await space.pages.change(folder.id, {
    title: "Papers",
    body: null,
    version: folder.version,
  });
  return { space, folder: folder.id };
};

test("the menu's new folder makes one at the top, ready to name", async () => {
  const space = sample();
  const createFolder = vi.spyOn(space.pages, "createFolder");
  const ask = show(space);
  await row("Readme");

  act(() => ask({ ask: "folder" }));

  await waitFor(() => expect(createFolder).toHaveBeenCalledOnce());
  const title = await screen.findByRole("textbox", { name: "Title" });
  await waitFor(() => expect(document.activeElement).toBe(title));
  expect(await row("Untitled folder")).toBeTruthy();
});

test("files dropped on a folder's row are sent into it, and a directory is said not to be", async () => {
  const { space, folder } = await withFolder(coworkNode("Readme"));
  const { files, started } = dropped(space);
  render(
    <Cowork
      openLink={openLink}
      account="grn:user:sam"
      core={{ coworkSpace: () => space, files: () => files }}
      space=""
      title="You"
    />,
  );

  const file = new File(["abc"], "scan.pdf");
  fireEvent.drop(await row("Papers"), {
    dataTransfer: {
      types: ["Files"],
      files: [file],
      items: [
        {
          kind: "file",
          webkitGetAsEntry: () => ({ isDirectory: false }),
          getAsFile: () => file,
        },
        {
          kind: "file",
          webkitGetAsEntry: () => ({ isDirectory: true }),
          getAsFile: () => null,
        },
      ],
    },
  });

  await waitFor(() =>
    expect(started).toEqual([{ name: "scan.pdf", parent: folder }]),
  );
  expect(
    await screen.findByText("Folders on this PC can't be added"),
  ).toBeTruthy();
  // The file is listed by its folder and left out of the tree.
  fireEvent.click(await row("Papers"));
  expect(await screen.findByText("scan.pdf")).toBeTruthy();
  expect(within(screen.getByRole("tree")).queryByText("scan.pdf")).toBeNull();
});

test("a row moved out of a shared folder says what changed and goes back", async () => {
  const { space, folder } = await withFolder(coworkNode("Readme"));
  const inside = coworkNode("Papers/Minutes");
  space.nodes.push(inside);
  await space.setShares(folder, [
    { recipient: "grn:acme/iam/user/bob", role: ShareRole.RoleComment },
  ]);
  show(space);
  fireEvent.click(await row("Papers"));

  fireEvent.keyDown(
    await screen.findByRole("button", { name: "More for Minutes" }),
    { key: "Enter" },
  );
  fireEvent.click(await screen.findByRole("menuitem", { name: "Move…" }));
  fireEvent.click(await screen.findByRole("option", { name: "Top level" }));

  // Asked before the move, which has not been made yet.
  expect(
    await screen.findByText(/into You changes who can see it/),
  ).toBeTruthy();
  expect(space.nodes.find((n) => n.id === inside.id)?.parent).toBe("Papers");
  button("Move");
  await waitFor(() =>
    expect(space.nodes.find((n) => n.id === inside.id)?.parent).toBe(""),
  );
  expect(await screen.findByText(/Moved “Minutes” into You/)).toBeTruthy();
  button("Undo");
  await waitFor(() =>
    expect(space.nodes.find((n) => n.id === inside.id)?.parent).toBe("Papers"),
  );
});

test("whoever may not manage a moved page is offered no way back", async () => {
  const { space, folder } = await withFolder(coworkNode("Readme"));
  const inside = coworkNode("Papers/Minutes");
  space.nodes.push(inside);
  await space.setShares(folder, [
    { recipient: "grn:acme/iam/user/bob", role: ShareRole.RoleComment },
  ]);
  const move = space.pages.move.bind(space.pages);
  vi.spyOn(space.pages, "move").mockImplementation(async (...asked) => ({
    ...(await move(...asked)),
    role: "edit",
  }));
  show(space);
  fireEvent.click(await row("Papers"));

  fireEvent.keyDown(
    await screen.findByRole("button", { name: "More for Minutes" }),
    { key: "Enter" },
  );
  fireEvent.click(await screen.findByRole("menuitem", { name: "Move…" }));
  fireEvent.click(await screen.findByRole("option", { name: "Top level" }));

  // Asked before the move, which has not been made yet.
  expect(
    await screen.findByText(/into You changes who can see it/),
  ).toBeTruthy();
  expect(space.nodes.find((n) => n.id === inside.id)?.parent).toBe("Papers");
  button("Move");

  expect(await screen.findByText(/A manager can move it back$/)).toBeTruthy();
  expect(screen.queryByRole("button", { name: "Undo" })).toBeNull();
});

test("a folder's list takes the picked order from the core", async () => {
  const { space } = await withFolder(coworkNode("Readme"));
  space.nodes.push(coworkNode("Papers/Zoo"), coworkNode("Papers/Ant"));
  const queryView = vi.spyOn(space.pages, "queryView");
  show(space);
  fireEvent.click(await row("Papers"));
  const names = () =>
    within(screen.getByRole("region", { name: "List" }))
      .getAllByText(/^(Zoo|Ant)$/)
      .map((el) => el.textContent);
  await waitFor(() => expect(names()).toEqual(["Zoo", "Ant"]));

  fireEvent.keyDown(screen.getByRole("button", { name: "Order" }), {
    key: "Enter",
  });
  fireEvent.click(await screen.findByRole("menuitem", { name: "Name" }));

  await waitFor(() => expect(names()).toEqual(["Ant", "Zoo"]));
  expect(queryView).toHaveBeenCalledWith(expect.any(String), "list", {
    property: "title",
    direction: "ascending",
  });
});

test("the order picked for a folder's list is kept on this PC", async () => {
  const { space } = await withFolder(coworkNode("Readme"));
  space.nodes.push(coworkNode("Papers/Zoo"), coworkNode("Papers/Ant"));
  show(space);
  fireEvent.click(await row("Papers"));
  fireEvent.keyDown(await screen.findByRole("button", { name: "Order" }), {
    key: "Enter",
  });
  fireEvent.click(await screen.findByRole("menuitem", { name: "Name" }));
  cleanup();

  show(space);
  fireEvent.click(await row("Papers"));

  await waitFor(() =>
    expect(
      within(screen.getByRole("region", { name: "List" }))
        .getAllByText(/^(Zoo|Ant)$/)
        .map((el) => el.textContent),
    ).toEqual(["Ant", "Zoo"]),
  );
});

test("a folder's find button searches the pages below it and opens one", async () => {
  const { space, folder } = await withFolder(coworkNode("Readme"));
  space.nodes.push(coworkNode("Papers/Minutes"));
  const search = vi.spyOn(space.pages, "search");
  show(space);
  fireEvent.click(await row("Papers"));

  fireEvent.click(
    await screen.findByRole("button", { name: "Find in this folder" }),
  );
  fireEvent.change(await screen.findByRole("combobox"), {
    target: { value: "min" },
  });
  fireEvent.click(await screen.findByRole("option", { name: "Minutes" }));

  expect(search).toHaveBeenCalledWith(folder, "min");
  await waitFor(() =>
    expect(
      screen.getByRole<HTMLInputElement>("textbox", { name: "Title" })
        .textContent,
    ).toBe("Minutes"),
  );
});

test("the palette is offered the folder commands for the page open", async () => {
  const space = sample();
  const offered = vi.fn();
  render(
    <Cowork
      openLink={openLink}
      account="grn:user:sam"
      core={{ coworkSpace: () => space }}
      space=""
      title="You"
      offerCommands={offered}
    />,
  );
  const labels = () =>
    offered.mock.lastCall?.[0]?.map((one: { label: string }) => one.label);
  await waitFor(() => expect(labels()).toEqual(["New folder"]));

  fireEvent.click(await row("Readme"));
  await waitFor(() =>
    expect(labels()).toEqual(["New folder", "Make it a folder"]),
  );

  const setFolder = vi.spyOn(space.pages, "setSheet");
  offered.mock.lastCall![0][1].run();
  await waitFor(() => expect(setFolder).toHaveBeenCalled());
  await waitFor(() =>
    expect(labels()).toEqual(["New folder", "Make it a page"]),
  );
});

test.each([
  [
    "a page read only",
    (page: StoredPage): StoredPage => ({ ...page, role: "view" }),
  ],
  [
    "a to-do",
    (page: StoredPage): StoredPage => ({
      ...page,
      properties: { status: "doing" } as never,
    }),
  ],
  [
    "a page with an assignee alone",
    (page: StoredPage): StoredPage => ({
      ...page,
      properties: { assignee: "grn:user:sam" } as never,
    }),
  ],
  [
    "a schedule",
    (page: StoredPage): StoredPage => ({
      ...page,
      properties: { when: { start: "2026-12-24" } } as never,
    }),
  ],
])("the palette offers no folder mark on %s", async (_, as) => {
  const space = sample();
  const { list, get } = space.pages;
  space.pages.list = async (trashed) => {
    const read = await list(trashed);
    return { ...read, pages: read.pages.map(as) };
  };
  space.pages.get = async (id) => as(await get(id));
  const offered = vi.fn();
  render(
    <Cowork
      openLink={openLink}
      account="grn:user:sam"
      core={{ coworkSpace: () => space }}
      space=""
      title="You"
      opening={{ id: "n-Readme" }}
      offerCommands={offered}
    />,
  );

  // A task stands in no tree, so the page is opened by its ID.
  await waitFor(() =>
    expect(screen.getByRole("textbox", { name: "Title" }).textContent).toBe(
      "Readme",
    ),
  );

  await waitFor(() =>
    expect(
      offered.mock.lastCall?.[0]?.map((one: { label: string }) => one.label),
    ).toEqual(["New folder"]),
  );
});

test("the palette offers no folder mark on a page opened in the trash", async () => {
  // Trashed by someone else: the read of the page says so.
  const space = sample();
  const { list, get } = space.pages;
  const gone = (page: StoredPage): StoredPage =>
    page.id === "n-Readme"
      ? { ...page, trashedAt: "2026-12-23T00:00:00Z" }
      : page;
  space.pages.list = async (trashed) => {
    const read = await list(trashed);
    return { ...read, pages: read.pages.map(gone) };
  };
  space.pages.get = async (id) => gone(await get(id));
  const offered = vi.fn();
  render(
    <Cowork
      openLink={openLink}
      account="grn:user:sam"
      core={{ coworkSpace: () => space }}
      space=""
      title="You"
      opening={{ id: "n-Readme" }}
      offerCommands={offered}
    />,
  );

  await waitFor(() =>
    expect(screen.getByRole("textbox", { name: "Title" }).textContent).toBe(
      "Readme",
    ),
  );

  expect(
    offered.mock.lastCall?.[0]?.map((one: { label: string }) => one.label),
  ).toEqual(["New folder"]);
});

test("a space not known to keep folders offers no way to make one", async () => {
  const space = sample();
  const { list } = space.pages;
  space.pages.list = async (trashed) => ({
    ...(await list(trashed)),
    folders: false,
  });
  show(space);

  // Asked before the menu opens, which hides the rest of the screen.
  await row("Readme");
  expect(screen.queryByRole("button", { name: "New folder" })).toBeNull();
  const menu = await rowMenu("Readme");
  expect(
    within(menu).queryByRole("menuitem", { name: "Make it a folder" }),
  ).toBeNull();
});

test("only a page is offered to be made a folder", async () => {
  show(
    fakeCowork([
      coworkNode("Readme", NodeType.NodePage),
      coworkNode("Scan.pdf", NodeType.NodeFile),
    ]),
  );
  const offered = { name: "Make it a folder" };

  const file = await rowMenu("Scan.pdf");
  expect(within(file).queryByRole("menuitem", offered)).toBeNull();
  fireEvent.keyDown(file, { key: "Escape" });

  const page = await rowMenu("Readme");
  expect(within(page).getByRole("menuitem", offered)).toBeTruthy();
});

test("files sent into a folder have the pages read once, after the last", async () => {
  const { space } = await withFolder(coworkNode("Readme"));
  const { files, started } = dropped(space);
  const list = vi.spyOn(space.pages, "list");
  render(
    <Cowork
      openLink={openLink}
      account="grn:user:sam"
      core={{ coworkSpace: () => space, files: () => files }}
      space=""
      title="You"
    />,
  );
  const folder = await row("Papers");
  const before = list.mock.calls.length;

  fireEvent.drop(folder, {
    dataTransfer: {
      types: ["Files"],
      items: [],
      files: ["a", "b", "c"].map((name) => new File([name], `${name}.pdf`)),
    },
  });

  await waitFor(() => expect(list.mock.calls.length).toBe(before + 1));
  expect(started).toHaveLength(3);
});

test("the template a parent keeps is offered first to a blank page there", async () => {
  const space = fakeCowork([coworkNode("Notes"), coworkNode("Notes/Tuesday")]);
  const above = await space.pages.get("n-Notes");
  await space.pages.setSheet(
    "n-Notes",
    { ...above.sheet, template: "Agenda" },
    above.version,
  );
  show(space)({ id: "n-Notes/Tuesday" });

  // The page's own comes before the built-in ones.
  const list = await screen.findByRole("region", { name: "My templates" });
  fireEvent.click(
    within(list).getByRole("button", { name: "Template of Notes" }),
  );
  await waitFor(async () =>
    expect((await space.pages.get("n-Notes/Tuesday")).body).toContain("Agenda"),
  );
});

test("a page of one's own is saved as a template and leaves its parent's alone", async () => {
  const space = fakeCowork([
    coworkNode("Notes"),
    coworkNode("Notes/Monday", NodeType.NodePage, { body: "Agenda" }),
  ]);
  const above = await space.pages.get("n-Notes");
  await space.pages.setSheet(
    "n-Notes",
    { ...above.sheet, template: "Kept" },
    above.version,
  );
  const save = vi.spyOn(space.pages, "saveTemplate");
  show(space)({ id: "n-Notes/Monday" });
  await screen.findByText("Agenda");
  await more();
  fireEvent.click(
    await screen.findByRole("menuitem", { name: /Save as template/ }),
  );

  expect(await screen.findByText("Saved as a template")).toBeTruthy();
  expect(save).toHaveBeenCalledWith("n-Notes/Monday");
  expect((await space.pages.get("n-Notes")).sheet.template).toBe("Kept");
});

test("a blank page of one's own offers the templates saved there", async () => {
  const space = fakeCowork([
    coworkNode("Visit", NodeType.NodePage, { body: "Agenda" }),
    coworkNode("Blank", NodeType.NodePage, { name: "" }),
  ]);
  await space.pages.saveTemplate("n-Visit");
  show(space)({ id: "n-Blank" });

  const list = await screen.findByRole("region", { name: "My templates" });
  expect(
    await within(list).findByRole("button", { name: "Visit" }),
  ).toBeTruthy();
});

test("a page in the trash is not offered to be saved as a template", async () => {
  const space = fakeCowork([
    coworkNode("Monday", NodeType.NodePage, { body: "Agenda" }),
  ]);
  const trashed = <T extends { id: string }>(page: T): T => ({
    ...page,
    trashedAt: "2026-12-01T00:00:00Z",
  });
  const { get, list } = space.pages;
  vi.spyOn(space.pages, "get").mockImplementation(async (id) =>
    trashed(await get.call(space.pages, id)),
  );
  vi.spyOn(space.pages, "list").mockImplementation(async (...of) => {
    const read = await list.apply(space.pages, of);
    return { ...read, pages: read.pages.map(trashed) };
  });
  show(space)({ id: "n-Monday" });
  await screen.findByText("Agenda");
  await more();
  await screen.findByRole("menu");
  expect(
    screen.queryByRole("menuitem", { name: /Save as template/ }),
  ).toBeNull();
});

test("an attendee who left the organization is said as that, and not by an ID", async () => {
  const space = fakeCowork([coworkNode("Sync", NodeType.NodeSchedule)]);
  space.nodes[0].schedule!.attendees = [LEFT];
  show(space, "Acme", "acme");

  fireEvent.click(await row("Sync"));

  expect(
    await screen.findByRole("button", { name: "Remove Former member" }),
  ).toBeTruthy();
  expect(document.body.textContent).not.toContain("u-left");
});

test("nobody is said to have left the person's own space", async () => {
  const space = fakeCowork([coworkNode("Sync", NodeType.NodeSchedule)]);
  space.nodes[0].schedule!.attendees = [LEFT];
  show(space);

  fireEvent.click(await row("Sync"));

  await screen.findByLabelText("Add an attendee");
  expect(screen.queryByText("Former member")).toBeNull();
});

test("lists an organization's files wherever they lie, under Files", async () => {
  show(
    fakeCowork(
      [
        coworkNode("Budget", NodeType.NodePage),
        coworkNode("Budget/prices.xlsx", NodeType.NodeFile),
        coworkNode("logo.png", NodeType.NodeFile),
      ],
      "server",
    ),
    "Acme",
    "o1",
  );
  fireEvent.click(await screen.findByRole("button", { name: "Files" }));

  const heading = await screen.findByRole("heading", { name: "Files" });
  const main = within(heading.closest("div.min-h-full") as HTMLElement);
  expect(
    main.getByRole("button", { name: /prices\.xlsx.*Budget/ }),
  ).toBeTruthy();
  expect(main.getByRole("button", { name: /logo\.png/ })).toBeTruthy();
  expect(main.queryByRole("button", { name: /^Budget/ })).toBeNull();
});

test("says there is no file yet where an organization has none", async () => {
  show(
    fakeCowork([coworkNode("Readme", NodeType.NodePage)], "server"),
    "Acme",
    "o1",
  );
  fireEvent.click(await screen.findByRole("button", { name: "Files" }));

  expect(await screen.findByText("No files yet")).toBeTruthy();
});

test("an organization's favorite is kept in the person's menu there, not on this PC", async () => {
  const space = fakeCowork([coworkNode("Readme")], "server");
  show(space, "Acme", "acme");
  fireEvent.click(await row("Readme"));

  await more();
  fireEvent.click(await screen.findByRole("menuitem", { name: /^Favorite/ }));

  await waitFor(() => expect(space.menu.favorites).toEqual(["n-Readme"]));
  expect(space.pinned).toEqual([]);
});

test("a folder hidden from the menu is kept hidden for the person, and moved nowhere", async () => {
  const { space, folder } = await withFolder(coworkNode("Readme"));
  const move = vi.spyOn(space.pages, "move");
  show(space);

  fireEvent.contextMenu(await row("Papers"));
  fireEvent.click(await screen.findByRole("menuitem", { name: "Hide" }));

  await waitFor(() => expect(space.menu.hidden).toEqual([folder]));
  expect(
    await screen.findByRole("button", { name: "1 hidden folders" }),
  ).toBeTruthy();
  expect(move).not.toHaveBeenCalled();
});

test("a page is saved as a template, and a blank page starts from it", async () => {
  const space = fakeCowork([
    coworkNode("Notes"),
    coworkNode("Notes/Visit", NodeType.NodePage, { body: "Agenda" }),
    coworkNode("Blank", NodeType.NodePage, { name: "" }),
  ]);
  // The page above keeps a template too, which saving writes over no more.
  const above = await space.pages.get("n-Notes");
  await space.pages.setSheet(
    above.id,
    { ...above.sheet!, template: "Old" },
    above.version,
  );
  const save = vi.spyOn(space.pages, "saveTemplate");
  const startFrom = vi.spyOn(space.pages, "startTemplate");
  const open = show(space, "Acme", "acme");
  open({ id: "n-Notes/Visit" });
  await screen.findByText("Agenda");
  await more();
  fireEvent.click(
    await screen.findByRole("menuitem", { name: /Save as template/ }),
  );
  expect(await screen.findByText("Saved as a template")).toBeTruthy();
  expect(save).toHaveBeenCalledWith("n-Notes/Visit");

  open({ id: "n-Blank" });
  const list = await screen.findByRole("region", { name: "My templates" });
  const card = await within(list).findByRole("button", { name: "Visit" });
  const about = card.getAttribute("aria-describedby")!;
  expect(document.getElementById(about)?.textContent).toBe("My template");
  fireEvent.click(card);

  await waitFor(() => expect(startFrom).toHaveBeenCalled());
  expect(startFrom.mock.calls[0].slice(1)).toEqual(["", "n-Blank"]);
  // The blank page it was picked on goes to the trash.
  await waitFor(async () =>
    expect((await space.pages.list(true)).pages.map((p) => p.id)).toEqual([
      "n-Blank",
    ]),
  );
  expect(await screen.findByText("Agenda")).toBeTruthy();
});

test("a blank page makes a new template and opens it", async () => {
  const space = fakeCowork([coworkNode("Blank")]);
  const save = vi.spyOn(space.pages, "saveTemplate");
  const get = vi.spyOn(space.pages, "get");
  show(space)({ id: "n-Blank" });

  fireEvent.click(await screen.findByRole("button", { name: "New template" }));

  await waitFor(() => expect(save).toHaveBeenCalledWith("n-Blank"));
  const made = (await save.mock.results[0].value).id;
  await waitFor(() => expect(get).toHaveBeenCalledWith(made));
});

test("a blank template offers no other template in its place", async () => {
  const space = fakeCowork([
    coworkNode("Visit", NodeType.NodePage, { body: "Agenda" }),
    coworkNode("Blank", NodeType.NodePage, { name: "" }),
  ]);
  const source = await space.pages.saveTemplate("n-Visit");
  const blank = await space.pages.get("n-Blank");
  const get = space.pages.get;
  space.pages.get = async (id) => {
    const page = await get(id);
    return id === blank.id
      ? { ...page, sheet: { ...page.sheet!, asTemplate: true } }
      : page;
  };
  const listed = vi.spyOn(space.pages, "templates");
  show(space)({ id: "n-Blank" });

  await screen.findByRole("button", { name: "Meeting notes" });
  expect(
    screen.queryByRole("button", { name: source.title || "Untitled" }),
  ).toBeNull();
  expect(screen.queryByRole("button", { name: "New template" })).toBeNull();
  expect(listed).not.toHaveBeenCalled();
});

test("a template shared with the whole organization says so on its card", async () => {
  const space = fakeCowork([
    coworkNode("Visit", NodeType.NodePage, { body: "Agenda" }),
    coworkNode("Blank"),
  ]);
  const visit = await space.pages.get("n-Visit");
  vi.spyOn(space.pages, "templates").mockResolvedValue([visit]);
  const get = space.pages.get;
  space.pages.get = async (id) => ({
    ...(await get(id)),
    ...(id === "n-Visit" && { shared: true }),
  });
  show(space, "Acme", "acme")({ id: "n-Blank" });

  const list = await screen.findByRole("region", { name: "My templates" });
  const card = await within(list).findByRole("button", { name: "Visit" });
  await waitFor(() => {
    const about = card.getAttribute("aria-describedby")!;
    expect(document.getElementById(about)?.textContent).toBe(
      "Whole organization",
    );
  });
});

// Starts from the one template of a space on its page "Blank".
const startOnBlank = async (
  space: ReturnType<typeof fakeCowork>,
  before?: () => Promise<unknown>,
) => {
  const source = await space.pages.saveTemplate("n-Visit");
  const startFrom = vi.spyOn(space.pages, "startTemplate");
  show(space, "Acme", "acme")({ id: "n-Blank" });
  const list = await screen.findByRole("region", { name: "My templates" });
  const card = await within(list).findByRole("button", { name: source.title });
  // What another writes into the page while the cards stand.
  await before?.();
  fireEvent.click(card);
  await waitFor(() => expect(startFrom).toHaveBeenCalled());
  const made = (await startFrom.mock.results[0].value).id;
  return { made };
};
const visit = () => coworkNode("Visit", NodeType.NodePage, { body: "Agenda" });
const trashedIds = async (space: ReturnType<typeof fakeCowork>) =>
  (await space.pages.list(true)).pages.map((p) => p.id);

test.each([
  ["a page", coworkNode("Blank/Inside")],
  ["a file", coworkNode("Blank/scan.pdf", NodeType.NodeFile)],
])(
  "a blank page that got %s inside stays when a template is started",
  async (_, inside) => {
    const space = fakeCowork([
      visit(),
      coworkNode("Blank", NodeType.NodePage, { name: "" }),
    ]);
    const get = vi.spyOn(space.pages, "get");

    const { made } = await startOnBlank(space, async () => {
      space.nodes.push(inside);
    });

    await waitFor(() => expect(get).toHaveBeenCalledWith(made));
    expect(await trashedIds(space)).toEqual([]);
  },
);

test("a blank page another gave a title stays when a template is started", async () => {
  const blank = coworkNode("Blank", NodeType.NodePage, { name: "" });
  const space = fakeCowork([visit(), blank]);
  const get = vi.spyOn(space.pages, "get");

  const { made } = await startOnBlank(space, async () => {
    space.nodes.find((n) => n.id === blank.id)!.name = "Theirs";
  });

  await waitFor(() => expect(get).toHaveBeenCalledWith(made));
  expect(await trashedIds(space)).toEqual([]);
});

test("a blank page given a title not yet kept stays when a template is started", async () => {
  const space = fakeCowork([
    visit(),
    coworkNode("Blank", NodeType.NodePage, { name: "" }),
  ]);
  vi.spyOn(space.pages, "change").mockReturnValue(new Promise(() => {}));
  const trash = vi.spyOn(space.pages, "trash");

  await startOnBlank(space, async () => {
    const title = screen.getByRole("textbox", { name: "Title" });
    title.textContent = "Mine";
    fireEvent.input(title);
  });

  // Time for the page to be read and, were it taken for empty, moved.
  await new Promise((done) => setTimeout(done, 200));
  expect(trash).not.toHaveBeenCalled();
});

test("the page made of a template opens though the blank one does not go", async () => {
  const space = fakeCowork([
    visit(),
    coworkNode("Blank", NodeType.NodePage, { name: "" }),
  ]);
  const trash = vi
    .spyOn(space.pages, "trash")
    .mockRejectedValue(new Error("no"));
  const get = vi.spyOn(space.pages, "get");

  const { made } = await startOnBlank(space);

  await waitFor(() => expect(trash).toHaveBeenCalledWith("n-Blank"));
  await waitFor(() => expect(get).toHaveBeenCalledWith(made));
});

test("a page's new title is its name in the list as soon as it is kept", async () => {
  // A space another PC keeps says nothing of its own writes.
  const space = sample();
  space.storage = "server";
  show(space, "You", "acme");
  fireEvent.click(await row("Readme"));
  await screen.findByText("There.");

  await retitle("Read me first");

  expect(
    await screen.findByRole("treeitem", { name: /Read me first/ }, SENT),
  ).toBeTruthy();
});

const meeting = () => {
  const space = fakeCowork([coworkNode("Sync", NodeType.NodeSchedule)]);
  space.nodes[0].schedule = {
    ...space.nodes[0].schedule!,
    start: new Date(2027, 0, 4, 13, 30).toISOString(),
    end: new Date(2027, 0, 4, 15, 0).toISOString(),
  };
  return space;
};

const timeOf = async (name: string) =>
  (await screen.findByLabelText(`${name} time`)) as HTMLInputElement;

test("a schedule's times are written on a 24-hour clock", async () => {
  const space = meeting();
  show(space);
  fireEvent.click(await row("Sync"));

  expect((await timeOf("Starts")).value).toBe("13:30");
  fireEvent.change(await timeOf("Ends"), { target: { value: "1745" } });
  button("Save");

  await waitFor(() =>
    expect(space.nodes[0].schedule!.end).toBe(
      new Date(2027, 0, 4, 17, 45).toISOString(),
    ),
  );
});

test("a schedule half written or ending before it starts is not saved", async () => {
  show(meeting());
  fireEvent.click(await row("Sync"));
  const save = () =>
    screen.getByRole("button", { name: "Save" }) as HTMLButtonElement;
  const end = await timeOf("Ends");

  fireEvent.change(end, { target: { value: "09:00" } });
  expect(save().disabled).toBe(true);
  expect(screen.getByRole("alert").textContent).toBe("Ends before it starts");

  fireEvent.change(end, { target: { value: "1" } });
  expect(save().disabled).toBe(true);

  fireEvent.change(end, { target: { value: "14:00" } });
  expect(save().disabled).toBe(false);
});

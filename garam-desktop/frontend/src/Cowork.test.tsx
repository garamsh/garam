import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { forgetUnsent } from "@garam/design/cowork/window/unsent";
import { afterEach, expect, test, vi } from "vitest";

import { CloseGuard } from "./CloseGuard";
import { Cowork, dropCowork, keepCowork } from "./Cowork";
import {
  type CoworkSpace,
  DrawerView,
  NodeType,
  RunOutcome,
  TodoStatus,
} from "./cowork";
import { LanguageProvider } from "./i18n";
import { stubCore } from "./stubCore";
import { coworkNode, fakeCowork } from "./stubCowork";
import { taskCalls } from "./tasks";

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
const show = (space: CoworkSpace, title = "You", id = "") =>
  render(
    <Cowork
      openLink={openLink}
      account="grn:user:sam"
      core={{ coworkSpace: () => space }}
      space={id}
      title={title}
    />,
  );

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

test("offers no copy of a file's page, whose copy would hold no file", async () => {
  show(
    fakeCowork([
      coworkNode("Plan", NodeType.NodePage),
      coworkNode("Scan.pdf", NodeType.NodeFile),
    ]),
  );
  const duplicate = () => screen.queryByRole("menuitem", { name: /Duplicate/ });
  fireEvent.click(await row("Scan.pdf"));
  await screen.findByRole("textbox", { name: /title/i });
  await more();
  await screen.findByRole("menu");
  expect(duplicate()).toBeNull();
  fireEvent.keyDown(screen.getByRole("menu"), { key: "Escape" });
  fireEvent.click(await row("Plan"));
  await waitFor(() =>
    expect(screen.getByRole("textbox", { name: /title/i }).textContent).toBe(
      "Plan",
    ),
  );
  await more();
  await screen.findByRole("menu");
  expect(duplicate()).not.toBeNull();
});

test("opens on the space's agenda and its pages, with where they are kept", async () => {
  show(sample());

  expect(await screen.findByText("My schedule")).toBeTruthy();
  expect(screen.getByText("My to-dos")).toBeTruthy();
  expect(await row("Readme")).toBeTruthy();
  expect(screen.getByText("Stored on this PC")).toBeTruthy();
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

test("a new page is made at the top and opened", async () => {
  const space = sample();
  show(space);
  await row("Readme");

  button("New page");

  await waitFor(() => expect(space.nodes).toHaveLength(5));
  expect(await screen.findByRole("textbox", { name: "Title" })).toBeTruthy();
});

test("a room, a schedule or a canvas is made by its name and type", async () => {
  const space = sample();
  show(space);
  await row("Readme");

  button("New room, schedule or canvas");
  const dialog = within(screen.getByRole("dialog"));
  fireEvent.change(dialog.getByRole("textbox", { name: "Name" }), {
    target: { value: "Lobby" },
  });
  fireEvent.click(dialog.getByRole("radio", { name: /^Chat room/ }));
  fireEvent.click(dialog.getByRole("button", { name: "Create" }));

  await waitFor(() =>
    expect(space.nodes.find((n) => n.name === "Lobby")?.type).toBe(
      NodeType.NodeChatRoom,
    ),
  );
  expect(await screen.findByRole("region", { name: "Lobby" })).toBeTruthy();
});

test("the palette makes a chat room or a canvas by its name", async () => {
  // The palette's list measures itself, which jsdom cannot.
  vi.stubGlobal(
    "ResizeObserver",
    class {
      observe() {}
      unobserve() {}
      disconnect() {}
    },
  );
  Element.prototype.scrollIntoView = vi.fn();
  const space = sample();
  show(space);
  await row("Readme");

  button("Search");
  fireEvent.click(await screen.findByText("New canvas"));
  const dialog = within(screen.getByRole("dialog"));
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
  fireEvent.click(await screen.findByRole("menuitem", { name: /Pin/ }));

  expect(await screen.findByRole("region", { name: "Pinned" })).toBeTruthy();
  expect(space.pinned).toEqual(["n-Readme"]);
  await more();
  fireEvent.click(await screen.findByRole("menuitem", { name: /Unpin/ }));
  await waitFor(() =>
    expect(screen.queryByRole("region", { name: "Pinned" })).toBeNull(),
  );
});

test("moves a page to the trash, restores it, and deletes one for good once asked", async () => {
  const space = sample();
  show(space);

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

  button("Trash");
  fireEvent.click(await screen.findByRole("button", { name: "Restore" }));
  expect(await screen.findByText("The trash is empty")).toBeTruthy();
  expect(await row("Readme")).toBeTruthy();

  await space.pages.trash("n-Standup");
  button("Bot memory");
  button("Trash");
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
  expect(screen.queryByText("Stored on this PC")).toBeNull();
  expect(screen.queryByRole("button", { name: "New page" })).toBeNull();

  fireEvent.click(unlock);
  expect(await screen.findByText("Stored on this PC")).toBeTruthy();
  expect(asked).toBe(1);
  expect(screen.queryByRole("button", { name: "Unlock keyring" })).toBeNull();
});

test("a Cowork opened while its keyring was unlocked elsewhere is drawn", async () => {
  const space = sample();
  let locked = "cowork.locked";
  let changed = () => {};
  space.pages.notices = async () => ({ locked, damaged: "" });
  space.pages.watch = (_, told) => {
    changed = told;
    return () => {};
  };
  show(space);
  await screen.findByRole("button", { name: "Unlock keyring" });

  locked = "";
  act(() => changed());

  expect(await screen.findByText("Stored on this PC")).toBeTruthy();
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

  expect(await screen.findByText("내 일정")).toBeTruthy();
  expect(screen.getByText("내 할 일")).toBeTruthy();
  expect(screen.getByText("이 PC에 저장")).toBeTruthy();
  expect(screen.getByRole("button", { name: "새 페이지" })).toBeTruthy();
  expect(screen.getByRole("button", { name: "휴지통" })).toBeTruthy();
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

test("a to-do given to a bot keeps the bot accountable, shows its runs and is marked done", async () => {
  const space = agendaSample();
  show(space);

  await unfold("Work");
  fireEvent.click(await row("Ship"));
  expect(await screen.findByText("No bot has run it yet")).toBeTruthy();
  const fields = () =>
    within(screen.getByLabelText("Assignee").closest("form")!);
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
    await fields().findByText("Saved"),
    "a save says it was saved",
  ).toBeTruthy();
  fireEvent.change(screen.getByLabelText("Assignee"), {
    target: { value: "" },
  });
  expect(fields().queryByText("Saved"), "a change takes it back").toBeNull();
  fireEvent.change(screen.getByLabelText("Assignee"), {
    target: { value: "loa" },
  });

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
  expect(screen.queryByRole("button", { name: "Ask a bot" })).toBeNull();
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
  fireEvent.change(dialog.getByLabelText("Add people or bots"), {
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
    await more();
    fireEvent.click(await screen.findByRole("menuitem", { name: /Export/ }));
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
    await more();
    fireEvent.click(await screen.findByRole("menuitem", { name }));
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
  expect(screen.queryByRole("button", { name: "Ask a bot" })).toBeNull();

  fireEvent.click(await row("Readme"));
  await screen.findByRole("textbox", { name: "Title" });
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

  fireEvent.click(await row("Plan"));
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

test("a page of one's own has no organization line in its sharing", async () => {
  show(sample());
  fireEvent.click(await row("Readme"));
  fireEvent.click(await screen.findByRole("button", { name: /^Share/ }));

  const dialog = within(await screen.findByRole("dialog"));
  expect(dialog.queryByText(/organization.s settings/)).toBeNull();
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
  expect(dialog.getByText(/organization.s settings/)).toBeTruthy();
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
    await screen.findByText("Not saved: the server cannot be reached"),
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
  await screen.findByText("Not saved: the server cannot be reached");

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
  space.pages.list = async (trashed) =>
    (await list(trashed)).map((p) => ({ ...p, role: "view" }));
  show(space, "Acme", "o1");
  fireEvent.click(await row("Readme"));
  await screen.findByText("There.");

  expect(
    screen
      .getByRole("textbox", { name: "Title" })
      .getAttribute("contenteditable"),
  ).toBe("false");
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
  show(space);
  await row("Tasks");
  button("New page");
  await waitFor(() => expect(space.nodes).toHaveLength(5));
  const id = space.nodes.at(-1)!.id;
  return { space, id, made: () => space.pages.get(id) };
};
const columns = () =>
  screen.queryAllByRole("columnheader").map((c) => c.textContent);
const start = async (name: string) =>
  fireEvent.click(await screen.findByRole("button", { name }));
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

  fireEvent.click(await screen.findByRole("button", { name: "Project" }));
  await waitFor(async () => {
    const page = await made();
    expect(page.title).toBe("Project");
    expect(page.body).toContain("## Goals");
    expect(page.sheet.views?.[0]).toMatchObject({
      id: "shown",
      layout: "table",
    });
  });
  // The pages inside are listed by the built-in properties.
  await waitFor(() =>
    expect(columns().join(" ")).toMatch(/Status.*Assignee.*Due/),
  );

  fireEvent.keyDown(document.body, { code: "KeyZ", ctrlKey: true });
  await waitFor(async () => {
    const page = await made();
    expect(page.title).toBe("");
    expect(page.body).toBe("");
    expect(page.sheet.views?.[0]?.id).toBe("table");
  });
  expect(columns()).toEqual([]);
  expect(screen.getByRole("button", { name: "Project" })).toBeTruthy();
});

test("the built-in templates are named in the person's language", async () => {
  localStorage.setItem("garam-desktop:language", "ko");
  render(
    <LanguageProvider
      core={{ language: async () => "ko", setLanguage: async () => "ko" }}
    >
      <Cowork
        openLink={openLink}
        account="grn:user:sam"
        core={{ coworkSpace: () => sample() }}
        space=""
        title="You"
      />
    </LanguageProvider>,
  );
  await row("Readme");
  button("새 페이지");
  expect(await screen.findByText("템플릿에서 시작")).toBeTruthy();
  for (const name of ["회의록", "할 일", "프로젝트", "주간 보고"])
    expect(screen.getByRole("button", { name })).toBeTruthy();
  localStorage.removeItem("garam-desktop:language");
});

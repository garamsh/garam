import userEvent from "@testing-library/user-event";
import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { stubLocalStorage } from "@garam/design/testing/storage";

import { App } from "../App";
import { LanguageProvider } from "../i18n";
import { Kind, type Participant } from "../core/hub";
import type { Core } from "../core/place";
import {
  leaveMenu,
  spaceMenu,
  toMenu,
  toPeople,
  toOrg,
  toStore,
} from "../testing/shellTesting";
import { orgColor, orgInitial } from "@garam/design/lib/org-color";
import { stubCore } from "../testing/stubCore";
import { taskCalls } from "../core/tasks";
import { workTaskCalls } from "../core/workTasks";
import { myInboxCalls } from "../inbox/arrivalsPort";
import { coworkNode, fakeCowork } from "../testing/stubCowork";
import { NodeType } from "../core/coworkCore";
import { organizationsOf } from "../testing/stubOrganization";

stubLocalStorage();

afterEach(() => {
  cleanup();
  localStorage.clear();
  vi.useRealTimers();
  vi.restoreAllMocks();
});

const orgs = [
  { id: "o1", name: "Acme" },
  { id: "o2", name: "Globex" },
];

const who = (id: string, name: string): Participant => ({
  id,
  name,
  kind: Kind.KindBot,
  role: "",
  look: "",
});

// The app, once it has read who is signed in.
async function show(core = stubCore()) {
  render(<App core={core} />);
  await screen.findByRole("button", { name: "Account" });
  await act(async () => {});
}

const click = (name: string | RegExp) =>
  fireEvent.click(screen.getByRole("button", { name }));
// The rows of the menu of the space shown, by name.
const rows = () =>
  within(spaceMenu())
    .getAllByRole("button")
    .filter((one) => one.hasAttribute("data-row"))
    .map((one) => one.textContent);
const row = (name: string) =>
  within(spaceMenu())
    .getAllByRole("button", { name })
    .find((one) => one.hasAttribute("data-row"))!;
// The rows of the menu marked as the screen shown.
const current = () =>
  within(spaceMenu())
    .queryAllByRole("button", { current: "page" })
    .filter((one) => one.hasAttribute("data-row"))
    .map((one) => one.textContent);

const eight = Array.from({ length: 8 }, (_, i) => ({
  id: `o${i + 1}`,
  name: `Org ${i + 1}`,
}));
const upper = ["Chat", "Inbox", "My bots", "My documents", "Skills"];
const lower = ["Teams", "Tasks", "Cowork"];

test.each([
  ["no", []],
  ["one", orgs.slice(0, 1)],
  ["eight", eight],
])("draws the menu of a person in %s organization", async (_, joined) => {
  await show(stubCore({ ...organizationsOf(joined, joined[0]?.id ?? "") }));

  expect(rows()).toEqual(
    joined.length ? [...upper, ...lower] : [...upper, "Tasks"],
  );
  expect(within(spaceMenu()).getByText("My space")).toBeDefined();
  expect(within(spaceMenu()).queryByText("Organization") === null).toBe(
    !joined.length,
  );
  if (!joined.length) {
    expect(
      screen.queryByRole("button", { name: /switch organization$/ }),
    ).toBeNull();
    return;
  }
  fireEvent.keyDown(
    screen.getByRole("button", { name: /switch organization$/ }),
    { key: "Enter" },
  );
  // Organizations alone: the person's own space is no entry of it.
  expect(
    (await screen.findAllByRole("menuitem")).map((one) => one.textContent),
  ).toEqual([
    ...joined.map((one) => `${orgInitial(one.name)}${one.name}`),
    "New organization",
  ]);
});

test("tints an organization's mark the same at the top", async () => {
  await show(stubCore({ ...organizationsOf(orgs, "o1") }));
  toMenu("Teams");

  const tint = orgColor("o1").split(" ")[0]!;
  const top = screen.getByRole("button", { name: "Acme, switch organization" });
  expect(top.firstElementChild?.className).toContain(tint);
});

test("keeps the upper menu and the screen shown where another organization is chosen", async () => {
  const chooseOrganization = vi.fn();
  const joined = organizationsOf(orgs, "o1");
  await show(
    stubCore({
      ...joined,
      chooseOrganization: async (id) => {
        chooseOrganization(id);
        return joined.chooseOrganization!(id);
      },
    }),
  );
  toMenu("Cowork");

  toOrg("Globex");

  await screen.findByRole("button", { name: "Globex, switch organization" });
  expect(chooseOrganization).toHaveBeenCalledWith("o2");
  expect(rows()).toEqual([...upper, ...lower]);
  // The screen is Acme's still, so Globex's Cowork row is not marked.
  const main = within(screen.getByRole("main"));
  expect(main.getByRole("navigation", { name: "Acme" })).toBeDefined();
  expect(main.getByRole("heading", { level: 1, name: "Recent" })).toBeDefined();
  expect(row("Cowork").getAttribute("aria-current")).toBeNull();
});

test("opens the new organization's tasks on switching from the other's", async () => {
  const task = (org: string, title: string) => ({
    org,
    orgName: org,
    id: title,
    title,
    status: "todo",
    stage: "doing",
    assignee: { id: "grn:acme/iam/bot/jin", name: "Jin", bot: true },
    requestedBy: { id: "grn:user:sam", name: "Sam", bot: false },
    links: [],
    moves: [],
    version: 1,
    last: {
      id: "m",
      move: "assign",
      at: "2026-12-20T09:00:00Z",
      status: "todo",
    },
  });
  vi.spyOn(workTaskCalls, "list").mockImplementation((async (
    done: boolean,
  ) => ({
    tasks: done ? [] : [task("o1", "Of Acme"), task("o2", "Of Globex")],
    orgs: [],
    orgsUnread: false,
    moving: false,
    more: false,
  })) as never);
  await show(stubCore({ ...organizationsOf(orgs, "o1") }));
  toMenu("Tasks");
  const main = () => within(screen.getByRole("main"));
  expect(await main().findByText("Of Acme")).toBeDefined();

  toOrg("Globex");

  expect(await main().findByText("Of Globex")).toBeDefined();
  expect(main().queryByText("Of Acme")).toBeNull();
});

test("opens a screen of the person's own without changing the chosen organization", async () => {
  const chooseOrganization = vi.fn(async () => {});
  await show(stubCore({ ...organizationsOf(orgs, "o1"), chooseOrganization }));

  toMenu("My documents");

  expect(current()).toEqual(["My documents"]);
  expect(chooseOrganization).not.toHaveBeenCalled();
});

test("lists the organization's bots and its people under Teams", async () => {
  const sam = {
    id: "u1",
    name: "Sam",
    since: "2026-12-01T00:00:00Z",
    role: "owner",
    you: false,
  };
  await show(
    stubCore({
      ...organizationsOf(orgs, "o1", "member"),
      members: async () => [sam],
    }),
  );

  toMenu("Teams");
  await toPeople("Sam");
  expect(
    await screen.findByRole("heading", { level: 1, name: "Your membership" }),
  ).toBeDefined();
  expect(current()).toEqual(["Teams"]);
});

test("gives a member the products alone in Settings", async () => {
  await show(stubCore({ ...organizationsOf(orgs, "o1", "member") }));
  await waitFor(() =>
    expect(rows()).toEqual([...upper, "Teams", "Tasks", "Cowork"]),
  );

  click("Settings");
  const settings = await within(spaceMenu()).findByRole("list", {
    name: "Organization settings",
  });
  expect(
    within(settings)
      .getAllByRole("button")
      .map((one) => one.textContent),
  ).toEqual(["Products"]);
  fireEvent.click(within(settings).getByRole("button", { name: "Products" }));
  expect(
    await screen.findByRole("heading", { level: 1, name: "Products" }),
  ).toBeDefined();
});

test("keeps a chat with this PC's bot in the person's own space, whatever organization is chosen", async () => {
  // Every card is in sight: one out of it is not read.
  vi.stubGlobal(
    "IntersectionObserver",
    class {
      constructor(
        private seen: (entries: { isIntersecting: boolean }[]) => void,
      ) {}
      observe() {
        this.seen([{ isIntersecting: true }]);
      }
      disconnect() {}
    },
  );
  const cards = vi.fn(async () => ({}));
  const made = {
    org: "",
    id: "t1",
    title: "Ship the notes",
    status: "todo",
    stage: "delivered",
    assignee: { id: "ada", name: "Ada", bot: true },
    requestedBy: { id: "owner", name: "Sam", bot: false },
    last: { id: "m1", move: "assign", at: "2026-12-22T09:00:00Z" },
    questions: 0,
    moves: [],
    links: [],
    origin: "chat/m7",
  } as never;
  vi.spyOn(workTaskCalls, "fromChat").mockResolvedValue([made]);
  vi.spyOn(workTaskCalls, "task").mockResolvedValue({ task: made } as never);
  const said = {
    id: "m7",
    kind: "chat",
    sender: "ada",
    recipient: "owner",
    group: "",
    body: "Ship the notes",
    repliedTo: "",
    sentAt: "2026-12-11T10:00:00Z",
    state: "sent",
    task: "",
  } as never;
  await show(
    stubCore({
      ...organizationsOf(orgs, "o1"),
      participants: async () => [who("ada", "Ada")],
      conversations: async () => [
        {
          with: "ada",
          name: "",
          title: "",
          archived: false,
          unread: 0,
          last: said,
        },
      ],
      conversation: async () => [said],
      tasks: { ...taskCalls, cards },
    }),
  );
  toMenu("Chat");
  await screen.findByRole("button", { name: /Ship the notes/ });

  toOrg("Globex");
  await screen.findByRole("button", { name: "Globex, switch organization" });
  await act(async () => {});

  expect(screen.getByRole("button", { name: /Ship the notes/ })).toBeDefined();
  expect(cards).not.toHaveBeenCalled();
});

test("marks Settings with what waits on the boards and opens them", async () => {
  await show(
    stubCore({
      ...organizationsOf(orgs, "o1"),
      organizationRole: async () => "admin",
      orgProducts: async () =>
        [{ id: "p1", name: "Shop", openItems: 2 }] as never,
    }),
  );
  await screen.findByRole("button", { name: /waiting/ });

  fireEvent.click(screen.getByRole("button", { name: /^Settings/ }));

  expect(
    await screen.findByRole("heading", { level: 1, name: "Products" }),
  ).toBeDefined();
});

test("folds a menu's list out under its row and back, the place marked either way", async () => {
  await show(stubCore({ ...organizationsOf(orgs, "o1") }));

  // A screen opened has its list folded out under its row.
  toMenu("My documents");
  const docs = row("My documents");
  expect(docs.getAttribute("aria-current")).toBe("page");
  expect(docs.getAttribute("aria-expanded")).toBe("true");
  // Open, the row is marked as well as folded (UI review round 2, D1).
  expect(docs.className).toContain("bg-sidebar-accent/60");
  // Nothing turns the column into another view to go back from.
  expect(screen.queryByRole("button", { name: /^Back to/ })).toBeNull();

  fireEvent.click(docs);
  expect(docs.getAttribute("aria-expanded")).toBe("false");
  // Folded, the row still says it is where the person is.
  expect(docs.getAttribute("aria-current")).toBe("page");
  expect(docs.className).toContain("bg-sidebar-accent/60");

  // The organization's Cowork is entered: its menu takes the column,
  // and the way back returns to the rows.
  toMenu("Cowork");
  expect(await within(spaceMenu()).findByRole("tree")).toBeDefined();
  // One landmark holds it, named Cowork by the menu's own.
  expect(within(spaceMenu()).queryByRole("navigation")).toBeNull();
  expect(current()).toEqual(["Recent"]);

  leaveMenu();
  expect(row("My documents").getAttribute("aria-current")).toBe("page");
});

test("gives a menu with no list no fold, and keeps its list on its screen", async () => {
  await show(stubCore({ ...organizationsOf(orgs, "o1") }));

  toMenu("Inbox");

  const inbox = row("Inbox");
  expect(inbox.getAttribute("aria-current")).toBe("page");
  expect(inbox.hasAttribute("aria-expanded")).toBe(false);
  expect(inbox.querySelector("svg.lucide-chevron-right")).toBeNull();
  expect(
    within(screen.getByRole("main")).getByRole("region", { name: "Inbox" }),
  ).toBeDefined();
  expect(within(spaceMenu()).queryByRole("region")).toBeNull();
});

test("walks the menu by the keys: Up and Down, Right to fold out, Left to fold", async () => {
  await show(stubCore({ ...organizationsOf(orgs, "o1") }));
  toMenu("My documents");

  const docs = row("My documents");
  docs.focus();
  fireEvent.keyDown(docs, { key: "ArrowLeft" });
  expect(docs.getAttribute("aria-expanded")).toBe("false");
  fireEvent.keyDown(docs, { key: "ArrowRight" });
  expect(docs.getAttribute("aria-expanded")).toBe("true");

  // Down goes on into the organization's group, past the rule.
  fireEvent.keyDown(docs, { key: "ArrowDown" });
  expect(document.activeElement).toBe(row("Skills"));
  fireEvent.keyDown(row("Skills"), { key: "ArrowDown" });
  expect(document.activeElement).toBe(row("Teams"));
  fireEvent.keyDown(row("Teams"), { key: "ArrowUp" });
  expect(document.activeElement).toBe(row("Skills"));
  // Teams keeps no list under its row, so there is nothing to fold out.
  expect(row("Teams").hasAttribute("aria-expanded")).toBe(false);
});

test("opens an organization's home from its name, which gives way to Chat with nothing for today", async () => {
  await show(stubCore({ ...organizationsOf(orgs, "o1") }));

  toMenu("My bots");
  toOrg("Acme");

  // Acme has nothing for today, so its home gives way to the chats
  // (ADR-0364, S3·1).
  await waitFor(() => expect(current()).toEqual(["Chat"]));
});

test("opens on Chat where the organization has something for today", async () => {
  await show({
    ...stubCore({ ...organizationsOf(orgs, "o1") }),
    participants: async () => [
      { id: "ada", kind: Kind.KindBot, name: "Ada", role: "", look: "" },
    ],
    coworkSpace: () =>
      fakeCowork([coworkNode("Read the notes", NodeType.NodeTodo)]),
  });

  expect(current()).toEqual(["Chat"]);
});

test("Cowork's column opens no Documents: its documents are pages there", async () => {
  await show(stubCore({ ...organizationsOf(orgs, "o1") }));

  toMenu("Cowork");

  await within(spaceMenu()).findByRole("tree");
  expect(screen.queryByRole("button", { name: "Documents" })).toBeNull();
});

test("opens the Store from Ctrl+K in an organization's space", async () => {
  await show(stubCore({ ...organizationsOf(orgs, "") }));

  toStore();

  expect(
    await screen.findByRole("heading", { level: 1, name: "Store" }),
  ).toBeDefined();
});

test("shows beside Inbox how much waits for the person", async () => {
  // A row of this PC's own, which garam's count leaves out.
  const here = (source: string, id: string) => ({
    id: `pc:${source}:${id}`,
    at: "2027-01-01T09:00:00Z",
    kind: "request",
    link: `pc:${source}:${id}`,
    of: { type: "request", id, source },
    turn: "yours",
    reply: "none",
    preview: "read",
    title: id,
    read: true,
    done: false,
  });
  vi.spyOn(myInboxCalls, "list").mockResolvedValue({
    rows: [here("held_comment", "c1"), here("address", "nas.example")],
    yours: 3,
    unread: 0,
    orgs: [],
    orgsUnread: false,
    pcUnread: false,
    moving: false,
    more: false,
  } as never);
  vi.spyOn(workTaskCalls, "list").mockResolvedValue({ tasks: [] } as never);

  await show();

  // Three of garam's, and a held comment and an address of this PC's.
  expect(
    (await screen.findByText("5 waiting for you")).previousSibling?.textContent,
  ).toBe("5");
});

test("opens the Store with no organization", async () => {
  await show();

  toStore();

  expect(
    await screen.findByRole("heading", { level: 1, name: "Store" }),
  ).toBeDefined();
});

test("opens Settings from the gear, with the person's and this PC's screens", async () => {
  await show(stubCore({ ...organizationsOf(orgs, "o1") }));

  click("Settings");

  expect(
    await screen.findByRole("heading", { level: 1, name: "Profile" }),
  ).toBeDefined();
  expect(
    within(spaceMenu()).getByRole("list", { name: "My settings" }),
  ).toBeDefined();
});

test("offers joining an organization from the + at the top", async () => {
  await show(stubCore({ ...organizationsOf(orgs, "") }));

  click("Join or create an organization");

  expect(
    await screen.findByRole("heading", {
      level: 1,
      name: "Join or create an organization",
    }),
  ).toBeDefined();
});

test("shows one screen at a time, with no tabs and no key of theirs", async () => {
  await show(stubCore({ ...organizationsOf(orgs, "o1") }));
  toMenu("My bots");
  toMenu("Cowork");

  expect(current()).toEqual(["Recent"]);
  expect(screen.queryByRole("tablist", { name: "Open screens" })).toBeNull();
  expect(screen.queryByRole("button", { name: "New tab" })).toBeNull();
  for (const key of ["t", "w"]) {
    const typed = new KeyboardEvent("keydown", {
      key,
      ctrlKey: true,
      cancelable: true,
    });
    act(() => {
      window.dispatchEvent(typed);
    });
    expect(typed.defaultPrevented).toBe(false);
  }
  expect(screen.queryByRole("menu")).toBeNull();
  expect(current()).toEqual(["Recent"]);
});

// A space whose Cowork holds a page and whose members are named.
const searched = () =>
  stubCore({
    ...organizationsOf(orgs, "o1"),
    coworkSpace: () =>
      fakeCowork([
        coworkNode("Roadmap", NodeType.NodePage),
        coworkNode("Plans", NodeType.NodeDrawer),
      ]),
    members: async () =>
      [{ id: "u2", name: "Rowan Kim", role: "member", you: false }] as never,
  });
const palette = () =>
  screen.getByRole("dialog", { name: /Find a page|Find, go, create/ });
const typeIn = (text: string) =>
  fireEvent.change(within(palette()).getByRole("combobox"), {
    target: { value: text },
  });
const options = () =>
  within(palette())
    .queryAllByRole("option")
    .map((one) => [one.textContent, one.getAttribute("aria-selected")]);

test("Ctrl+K lists the ways to go and the commands with their keys before a word is typed", async () => {
  await show(searched());
  toMenu("Teams");

  fireEvent.keyDown(window, { key: "k", ctrlKey: true });
  await screen.findByRole("dialog", { name: /Find a page/ });
  expect(options()).toEqual([
    ["Chat", "true"],
    ["Inbox", "false"],
    ["My bots", "false"],
    ["My documents", "false"],
    ["Skills", "false"],
    ["Teams", "false"],
    ["Tasks", "false"],
    ["Cowork", "false"],
    ["Organization bots", "false"],
    ["Store", "false"],
    ["RecentCowork", "false"],
    ["New pageCowork", "false"],
    ["New chat roomCowork", "false"],
    ["New scheduleCowork", "false"],
    ["New canvasCowork", "false"],
    ["TrashCowork", "false"],
  ]);

  fireEvent.click(within(palette()).getByRole("option", { name: "Cowork" }));
  expect(screen.queryByRole("dialog")).toBeNull();
  expect(current()).toEqual(["Recent"]);
});

test("Ctrl+K lists the person's schedules and to-dos by the group's name", async () => {
  await show({
    ...stubCore(),
    coworkSpace: () =>
      fakeCowork([
        coworkNode("Ship", NodeType.NodeTodo),
        coworkNode("Weekly sync", NodeType.NodeSchedule),
      ]),
  });

  fireEvent.keyDown(window, { key: "k", ctrlKey: true });
  await screen.findByRole("dialog");
  await act(async () => {});
  typeIn("my to-dos");
  expect(options().map(([name]) => name)).toEqual(["Ship"]);
  typeIn("my schedule");
  expect(options()).toHaveLength(1);
  within(palette()).getByRole("option", { name: /^Weekly sync/ });
});

test("Ctrl+K finds a group's screens by the start of its name", async () => {
  await show(searched());

  fireEvent.keyDown(window, { key: "k", ctrlKey: true });
  await screen.findByRole("dialog", { name: /Find a page/ });
  typeIn("sett");
  const found = options().map(([text]) => text);
  expect(found.length).toBeGreaterThan(1);
  expect(found.every((text) => text?.endsWith("Settings"))).toBe(true);
  expect(found).toContain("ProfileSettings");
});

test("Ctrl+K finds pages, people and settings by name and opens one by the keys alone", async () => {
  await show(searched());
  toMenu("Teams");

  fireEvent.click(screen.getByRole("button", { name: /^Search/ }));
  await screen.findByRole("dialog", { name: /Find a page/ });
  await vi.waitFor(() => {
    typeIn("ro");
    expect(options()).toEqual([
      ["RoadmapCowork", "true"],
      ["Rowan KimPeople", "false"],
      ["ProfileSettings", "false"],
      ["ProductsSettings", "false"],
      ["New chat roomCowork", "false"],
    ]);
  });
  // A folder is found too, as the menu shows it among the pages.
  typeIn("plans");
  expect(options()).toEqual([["PlansCowork", "true"]]);
  typeIn("zzz");
  expect(options()).toEqual([]);
  expect(within(palette()).getByText("Nothing found")).toBeDefined();

  typeIn("ro");
  const box = within(palette()).getByRole("combobox");
  fireEvent.keyDown(box, { key: "ArrowDown" });
  expect(options()[1]).toEqual(["Rowan KimPeople", "true"]);
  fireEvent.keyDown(box, { key: "ArrowUp" });
  fireEvent.keyDown(box, { key: "Enter" });

  expect(screen.queryByRole("dialog")).toBeNull();
  await vi.waitFor(() =>
    expect(
      within(spaceMenu())
        .getByRole("treeitem", { name: /^Roadmap/ })
        .getAttribute("aria-current"),
    ).toBe("page"),
  );
  // The page is marked in the tree, and no row above it.
  expect(current()).toEqual([]);

  fireEvent.keyDown(window, { key: "k", ctrlKey: true });
  await screen.findByRole("dialog", { name: "Find, go, create…" });
  await vi.waitFor(() => {
    typeIn("rowan");
    expect(options()).toEqual([["Rowan KimPeople", "true"]]);
  });
  fireEvent.keyDown(within(palette()).getByRole("combobox"), {
    key: "Enter",
  });
  expect(
    await screen.findByRole("heading", { level: 1, name: "Rowan Kim" }),
  ).toBeDefined();

  fireEvent.keyDown(window, { key: "k", ctrlKey: true });
  await screen.findByRole("dialog", { name: /Find a page/ });
  typeIn("look");
  fireEvent.keyDown(within(palette()).getByRole("combobox"), {
    key: "Enter",
  });
  expect(
    await screen.findByRole("heading", { level: 1, name: "Look and language" }),
  ).toBeDefined();
});
test("goes to the chats by the menu, with nothing floating over the screen", async () => {
  await show(
    stubCore({
      ...organizationsOf(orgs, "o1"),
      participants: async () => [who("ada", "Ada")],
    }),
  );
  expect(screen.queryByRole("button", { name: "Chats" })).toBeNull();

  toMenu("Chat");

  await vi.waitFor(() =>
    expect(row("Chat").getAttribute("aria-current")).toBe("page"),
  );
  expect(current()).toEqual(["Chat"]);
  expect(screen.queryByRole("dialog")).toBeNull();
});

test("words the column and the menu in Korean", async () => {
  localStorage.setItem("garam-desktop:language", "ko");
  render(
    <LanguageProvider
      core={{ language: async () => "ko", setLanguage: async () => "ko" }}
    >
      <App core={stubCore({ ...organizationsOf(orgs, "o1") })} />
    </LanguageProvider>,
  );
  await screen.findByRole("button", { name: "계정" });
  await act(async () => {});

  expect(
    screen.getByRole("button", { name: "Acme, 조직 바꾸기" }),
  ).toBeDefined();
  expect(screen.getByRole("separator", { name: "메뉴 너비" })).toBeDefined();
  expect(screen.getByRole("button", { name: /^찾기/ })).toBeDefined();
  expect(screen.getByRole("button", { name: "설정" })).toBeDefined();
  expect(
    within(screen.getByRole("navigation", { name: "메뉴" }))
      .getAllByRole("button")
      .filter((one) => one.hasAttribute("data-row"))
      .map((one) => one.textContent),
  ).toEqual([
    "채팅",
    "받은 편지함",
    "내 봇",
    "내 문서",
    "스킬",
    "팀",
    "태스크",
    "Cowork",
  ]);
});

test.each(["Chat", "Inbox", "My bots", "My documents"])(
  "Ctrl+K on %s finds and makes the person's own documents, whatever organization is chosen",
  async (screenName) => {
    const spaces: string[] = [];
    await show(
      stubCore({
        ...organizationsOf(orgs, "o1"),
        coworkSpace: (space: string) => {
          spaces.push(space);
          return fakeCowork([
            coworkNode(space ? "Theirs" : "Mine", NodeType.NodePage),
          ]);
        },
      }),
    );
    toMenu(screenName);
    spaces.length = 0;

    fireEvent.keyDown(window, { key: "k", ctrlKey: true });
    await screen.findByRole("dialog", { name: /Find|go|create/ });
    const words = () => options().map(([text]) => text);
    await vi.waitFor(() => {
      typeIn("mine");
      // In Cowork a page is told apart by the one above it, none here.
      expect(words()).toEqual([
        screenName === "My documents" ? "Mine" : "MineMy documents",
      ]);
    });
    typeIn("new page");
    expect(words()).toEqual(["New pageMy documents"]);
    expect(spaces).not.toContain("o1");
  },
);

test("forgets what the search opened once another screen is shown", async () => {
  await show(
    stubCore({
      ...organizationsOf(orgs, "o1"),
      coworkSpace: () =>
        fakeCowork([
          coworkNode("Roadmap", NodeType.NodePage),
          coworkNode("Notes", NodeType.NodePage),
        ]),
    }),
  );
  toMenu("Teams");

  fireEvent.keyDown(window, { key: "k", ctrlKey: true });
  await screen.findByRole("dialog", { name: /Find/ });
  await vi.waitFor(() => {
    typeIn("road");
    expect(options()).toEqual([["RoadmapCowork", "true"]]);
  });
  fireEvent.keyDown(within(palette()).getByRole("combobox"), {
    key: "Enter",
  });
  const roadmap = () =>
    within(spaceMenu()).queryByRole("treeitem", { name: /^Roadmap/ });
  await vi.waitFor(() =>
    expect(roadmap()?.getAttribute("aria-current")).toBe("page"),
  );

  fireEvent.click(
    within(spaceMenu()).getByRole("treeitem", { name: /^Notes/ }),
  );
  toMenu("My bots");
  toMenu("Cowork");

  await vi.waitFor(() => expect(roadmap()).not.toBeNull());
  expect(roadmap()?.getAttribute("aria-current")).toBeNull();
  expect(
    within(spaceMenu())
      .getByRole("treeitem", { name: /^Notes/ })
      .getAttribute("aria-current"),
  ).toBe("page");
});

test("Ctrl+K runs nothing on a key that ends an input method's word", async () => {
  await show(searched());

  fireEvent.keyDown(window, { key: "k", ctrlKey: true });
  await screen.findByRole("dialog", { name: /Find a page/ });
  const box = within(palette()).getByRole("combobox");
  typeIn("pro");
  fireEvent.keyDown(box, { key: "Enter", isComposing: true });
  fireEvent.keyDown(box, { key: "Enter", keyCode: 229 });
  fireEvent.keyDown(box, { key: "ArrowDown", keyCode: 229 });

  expect(screen.getByRole("dialog", { name: /Find a page/ })).toBeDefined();
  expect(options()[0]?.[1]).toBe("true");

  fireEvent.keyDown(box, { key: "Enter" });
  expect(screen.queryByRole("dialog")).toBeNull();
});

test("changes a screen on the next frame, with no fade", async () => {
  const animate = vi.fn();
  HTMLElement.prototype.animate = animate;
  try {
    await show();
    toMenu("My documents");
    expect(row("My documents").getAttribute("aria-current")).toBe("page");
    expect(animate).not.toHaveBeenCalled();
  } finally {
    // @ts-expect-error jsdom has no animate of its own
    delete HTMLElement.prototype.animate;
  }
});

test("Cowork's menu makes a page and goes home, and its row to the trash", async () => {
  await show(searched());
  toMenu("Cowork");
  const tree = () => within(spaceMenu()).findByRole("tree");
  await tree();

  // The "Pages" title line's: the menu's own title line has none.
  fireEvent.keyDown(within(spaceMenu()).getByRole("button", { name: "Make" }), {
    key: "Enter",
  });
  fireEvent.click(await screen.findByRole("menuitem", { name: "New page" }));
  await screen.findByRole("textbox", { name: "Title" });

  fireEvent.click(row("Recent"));
  expect(
    await screen.findByRole("heading", { level: 1, name: "Recent" }),
  ).toBeDefined();

  leaveMenu();
  fireEvent.keyDown(
    within(spaceMenu()).getByRole("button", { name: "Cowork menu" }),
    { key: "Enter" },
  );
  expect(
    (await screen.findAllByRole("menuitem")).map((one) => one.textContent),
  ).toEqual(["New folder", "Trash"]);
  fireEvent.click(screen.getByRole("menuitem", { name: "Trash" }));
  expect(await screen.findByText("The trash is empty")).toBeDefined();
});

const back = () =>
  fireEvent.click(screen.getByRole("button", { name: "Back" }));

test("Cowork's way back leads to the screen it was entered from", async () => {
  await show(stubCore({ ...organizationsOf(orgs, "o1") }));
  toMenu("Teams");
  toMenu("Cowork");

  back();

  expect(current()).toEqual(["Teams"]);
});

test("Cowork's way back leads to Chat once another organization is chosen", async () => {
  await show(stubCore({ ...organizationsOf(orgs, "o1") }));
  toMenu("Teams");
  toMenu("Cowork");

  leaveMenu();
  toOrg("Globex");
  await screen.findByRole("button", { name: "Globex, switch organization" });
  toMenu("Cowork");
  back();

  await waitFor(() => expect(current()).toEqual(["Chat"]));
});

test("a window opened again leads Cowork's way back to the screen it opened on", async () => {
  await show(stubCore({ ...organizationsOf(orgs, "o1") }));
  const opened = current();
  toMenu("Cowork");

  back();

  expect(current()).toEqual(opened);
});

test("Cowork's search finds its pages and nothing else", async () => {
  await show(searched());
  toMenu("Cowork");
  await within(spaceMenu()).findByRole("tree");

  fireEvent.click(screen.getByRole("button", { name: "Find in Cowork" }));
  const found = await screen.findByRole("dialog", { name: "Find in Cowork" });
  await within(found).findAllByRole("option");
  expect(within(found).getByRole("option", { name: /Plans/ })).toBeDefined();
  fireEvent.change(within(found).getByRole("combobox"), {
    target: { value: "trash" },
  });
  expect(within(found).queryByRole("option", { name: /Trash/ })).toBeNull();
});

// What has the focus once the row's menu entered Cowork: the way back,
// or the title of the folder it made.
test.each([
  ["Trash", "button", "Back"],
  ["New folder", "textbox", "Title"],
])(
  "keeps the focus where the row's menu enters Cowork by %s",
  async (item, role, name) => {
    await show(searched());
    const user = userEvent.setup();
    await user.click(
      within(spaceMenu()).getByRole("button", { name: "Cowork menu" }),
    );

    await user.click(await screen.findByRole("menuitem", { name: item }));

    await waitFor(() =>
      expect(document.activeElement).toBe(screen.getByRole(role, { name })),
    );
  },
);

test("the search opened in Cowork lists pages before a word is typed", async () => {
  await show(searched());
  toMenu("Cowork");
  await within(spaceMenu()).findByRole("tree");

  fireEvent.keyDown(window, { key: "k", ctrlKey: true });
  await screen.findByRole("dialog", { name: "Find, go, create…" });

  await vi.waitFor(() =>
    expect(options()[0]?.[0]).toMatch(/^RoadmapCowork|^Roadmap/),
  );
});

test("the search opened in Cowork says where a page is, under one name for its commands", async () => {
  await show(
    stubCore({
      ...organizationsOf(orgs, "o1"),
      coworkSpace: () =>
        fakeCowork([
          coworkNode("Plans", NodeType.NodeDrawer),
          coworkNode("Plans/Launch", NodeType.NodePage),
        ]),
    }),
  );
  toMenu("Cowork");
  await within(spaceMenu()).findByRole("tree");

  fireEvent.keyDown(window, { key: "k", ctrlKey: true });
  await screen.findByRole("dialog", { name: "Find, go, create…" });

  await vi.waitFor(() =>
    expect(options().map(([text]) => text)).toContain("LaunchPlans"),
  );
  expect(within(palette()).getAllByText("Commands")).toHaveLength(1);
  expect(within(palette()).queryByText("Go to")).toBeNull();
  expect(
    document.querySelector('[data-slot="dialog-overlay"]')?.className,
  ).toContain("flat-shade");
});

test("marks Chat's row while something is unread and its list is not out", async () => {
  await show(
    stubCore({
      participants: async () => [
        { id: "ada", name: "Ada", kind: "bot", role: "", look: "" } as never,
      ],
      conversations: async () => [
        {
          with: "ada",
          unread: 2,
          name: "",
          title: "",
          archived: false,
          last: {
            id: "1",
            kind: "chat",
            sender: "ada",
            recipient: "owner",
            group: "",
            body: "Hi",
            repliedTo: "",
            sentAt: "2026-12-11T10:00:00Z",
            state: "sent",
            task: "",
          },
        } as never,
      ],
    }),
  );

  // Leaving Chat takes its list away.
  click("Inbox");

  expect(
    await within(spaceMenu()).findByRole("button", {
      name: /^Chat ?2 unread$/,
    }),
  ).toBeDefined();
});

test("Ctrl+K on a Cowork page offers its views, and runs the one chosen", async () => {
  vi.stubGlobal(
    "ResizeObserver",
    class {
      observe() {}
      disconnect() {}
    },
  );
  await show(searched());
  toMenu("Cowork");
  fireEvent.click(await screen.findByRole("treeitem", { name: /Roadmap/ }));
  await screen.findByRole("textbox", { name: "Title" });

  fireEvent.keyDown(window, { key: "k", ctrlKey: true });
  await screen.findByRole("dialog", { name: /Find, go, create/ });
  typeIn("view: table");
  fireEvent.click(within(palette()).getByRole("option", { name: /Table/ }));

  expect(await screen.findByRole("tab", { name: "Table" })).toBeTruthy();
});

test("reads a role that could not be read again on coming back to the window", async () => {
  const organizationRole = vi
    .fn<(org: string) => Promise<string>>()
    .mockRejectedValue(new Error("unreachable"));
  await show(stubCore({ ...organizationsOf(orgs, "o1"), organizationRole }));
  await waitFor(() => expect(organizationRole).toHaveBeenCalled());
  await act(async () => {});
  expect(consoleRow()).toBeNull();

  organizationRole.mockResolvedValue("admin");
  await act(async () => {
    window.dispatchEvent(new Event("focus"));
  });

  expect(consoleRow()).not.toBeNull();
});

test("reads the organizations again when their list is opened", async () => {
  const core = stubCore(organizationsOf(orgs, "o1"));
  const organizations = vi.fn(core.organizations);
  await show({ ...core, organizations });
  await act(async () => {});
  const before = organizations.mock.calls.length;

  fireEvent.keyDown(
    screen.getByRole("button", { name: /switch organization$/ }),
    { key: "Enter" },
  );
  await act(async () => {});

  expect(organizations.mock.calls.length).toBe(before + 1);
});

test("reads the organizations again when the window shows again", async () => {
  const core = stubCore(organizationsOf(orgs, "o1"));
  const organizations = vi.fn(core.organizations);
  await show({ ...core, organizations });
  await act(async () => {});
  const before = organizations.mock.calls.length;

  await act(async () => {
    document.dispatchEvent(new Event("visibilitychange"));
  });

  expect(organizations.mock.calls.length).toBe(before + 1);
});

const consoleRow = () =>
  screen.queryByRole("button", { name: "Garam Console" });

test("opens the console's screen for each organization screen the app leaves to it", async () => {
  const openLink = vi.fn();
  await show(
    stubCore({
      ...organizationsOf(orgs, "o1"),
      organizationRole: async () => "admin",
      web: async () => "https://garam.test",
      openLink,
    }),
  );
  await waitFor(() => expect(consoleRow()).not.toBeNull());

  fireEvent.click(consoleRow()!);
  await waitFor(() =>
    expect(openLink).toHaveBeenCalledWith("https://garam.test/console/orgs/o1"),
  );
  for (const [name, section] of [
    ["General", "settings"],
    ["Members", "members"],
    ["Permissions", "permissions"],
    ["Access", "audit"],
    ["Connectors", "connectors"],
  ]) {
    fireEvent.keyDown(window, { key: "k", ctrlKey: true });
    const palette = await screen.findByRole("dialog");
    fireEvent.change(within(palette).getByRole("combobox"), {
      target: { value: name },
    });
    fireEvent.click(
      within(palette).getByRole("option", {
        name: new RegExp(`${name}.*Garam Console`),
      }),
    );
    await waitFor(() =>
      expect(openLink).toHaveBeenLastCalledWith(
        `https://garam.test/console/orgs/o1/${section}`,
      ),
    );
  }
});

test("offers a member who may apply skills the console's skills alone", async () => {
  const openLink = vi.fn();
  await show(
    stubCore({
      ...organizationsOf(orgs, "o1", "member"),
      web: async () => "https://garam.test",
      openLink,
      skills: {
        list: async () => ({ mayApply: true, items: [] }),
      } as unknown as Core["skills"],
    }),
  );
  await waitFor(() => expect(consoleRow()).not.toBeNull());

  fireEvent.click(consoleRow()!);

  await waitFor(() =>
    expect(openLink).toHaveBeenCalledWith(
      "https://garam.test/console/orgs/o1/skills",
    ),
  );
});

test("offers a member the organization does not deny its products the console's products", async () => {
  const openLink = vi.fn();
  await show(
    stubCore({
      ...organizationsOf(orgs, "o1", "member"),
      checkPermissions: async (_org, checks) =>
        checks.map((check) => ({
          ...check,
          decision: check.action === "iam:product.work" ? "allow" : "deny",
        })),
      web: async () => "https://garam.test",
      openLink,
    }),
  );
  await waitFor(() => expect(consoleRow()).not.toBeNull());

  fireEvent.click(consoleRow()!);

  await waitFor(() =>
    expect(openLink).toHaveBeenCalledWith(
      "https://garam.test/console/orgs/o1/products",
    ),
  );
});

test("offers a member who may apply no skills no way to the console", async () => {
  await show(stubCore({ ...organizationsOf(orgs, "o1", "member") }));
  await waitFor(() => expect(rows()).toContain("Teams"));

  expect(consoleRow()).toBeNull();
  fireEvent.keyDown(window, { key: "k", ctrlKey: true });
  const palette = await screen.findByRole("dialog");
  fireEvent.change(within(palette).getByRole("combobox"), {
    target: { value: "Members" },
  });
  expect(
    within(palette).queryByRole("option", { name: /Garam Console/ }),
  ).toBeNull();
});

test("Ctrl+K shows nothing of the space left behind while the one shown is read", async () => {
  await show(
    stubCore({
      ...organizationsOf(orgs, "o1"),
      coworkSpace: (at) => ({
        ...fakeCowork([coworkNode("Roadmap", NodeType.NodePage)]),
        ...(at === "o1" ? {} : { tree: () => new Promise<never>(() => {}) }),
      }),
    }),
  );
  toMenu("Cowork");
  fireEvent.keyDown(window, { key: "k", ctrlKey: true });
  await screen.findByRole("dialog", { name: /Find/ });
  await vi.waitFor(() => {
    typeIn("road");
    expect(options()).toEqual([["Roadmap", "true"]]);
  });
  fireEvent.keyDown(window, { key: "k", ctrlKey: true });

  toMenu("My documents");
  fireEvent.keyDown(window, { key: "k", ctrlKey: true });
  await screen.findByRole("dialog", { name: /Find/ });
  typeIn("road");

  expect(options()).toEqual([]);
});

test("Ctrl+K's New page makes it in My documents from a screen of the person's own", async () => {
  const made: string[] = [];
  await show(
    stubCore({
      ...organizationsOf(orgs, "o1"),
      coworkSpace: (at) => {
        const space = fakeCowork([]);
        return {
          ...space,
          pages: {
            ...space.pages,
            create: (...args: Parameters<typeof space.pages.create>) => {
              made.push(at);
              return space.pages.create(...args);
            },
          },
        };
      },
    }),
  );
  toMenu("My bots");

  fireEvent.keyDown(window, { key: "k", ctrlKey: true });
  await screen.findByRole("dialog", { name: /Find/ });
  typeIn("new page");
  fireEvent.keyDown(within(palette()).getByRole("combobox"), {
    key: "Enter",
  });

  await vi.waitFor(() => expect(made).toEqual([""]));
});

test("keeps whether Teams shows the dashboard or the list", async () => {
  const core = stubCore({
    ...organizationsOf(orgs, "o1"),
    teams: async () => [
      {
        id: "t1",
        grn: "grn:o1/iam/group/t1",
        name: "Core",
        parent: "",
        about: "",
        contact: "",
      },
    ],
  });
  await show(core);
  toMenu("Teams");
  fireEvent.mouseDown(await screen.findByRole("tab", { name: "List" }));
  cleanup();

  await show(core);
  toMenu("Teams");
  expect(
    (await screen.findByRole("tab", { name: "List" })).getAttribute(
      "aria-selected",
    ),
  ).toBe("true");
});

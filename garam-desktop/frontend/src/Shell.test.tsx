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

import { App } from "./App";
import { LanguageProvider } from "./i18n";
import { Kind, type Participant } from "./hub";
import { spaceMenu, toMenu, toTeamsList, toOrg } from "./shellTesting";
import { orgColor, orgInitial } from "@garam/design/lib/org-color";
import { stubCore } from "./stubCore";
import { TASK_WAIT, taskCalls } from "./tasks";
import { coworkNode, fakeCowork } from "./stubCowork";
import { NodeType } from "./coworkCore";
import { organizationsOf } from "./stubOrganization";

stubLocalStorage();

afterEach(() => {
  cleanup();
  localStorage.clear();
  vi.useRealTimers();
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
const tabs = () =>
  within(screen.getByRole("tablist", { name: "Open screens" }))
    .getAllByRole("tab")
    .map((tab) => [tab.textContent, tab.getAttribute("aria-selected")]);

const eight = Array.from({ length: 8 }, (_, i) => ({
  id: `o${i + 1}`,
  name: `Org ${i + 1}`,
}));
const upper = ["Chat", "Inbox", "My bots", "My documents"];
const lower = ["Teams", "Cowork", "Manage"];

test.each([
  ["no", []],
  ["one", orgs.slice(0, 1)],
  ["eight", eight],
])("draws the menu of a person in %s organization", async (_, joined) => {
  await show(stubCore({ ...organizationsOf(joined, joined[0]?.id ?? "") }));

  expect(rows()).toEqual(joined.length ? [...upper, ...lower] : upper);
  expect(within(spaceMenu()).getByText("My space")).toBeDefined();
  expect(within(spaceMenu()).queryByText("Organization") === null).toBe(
    !joined.length,
  );
  if (!joined.length) {
    expect(
      screen.queryByRole("button", { name: "Switch organization" }),
    ).toBeNull();
    return;
  }
  fireEvent.keyDown(
    screen.getByRole("button", { name: "Switch organization" }),
    { key: "Enter" },
  );
  // Organizations alone: the person's own space is no entry of it.
  expect(
    (await screen.findAllByRole("menuitem")).map((one) => one.textContent),
  ).toEqual(joined.map((one) => `${orgInitial(one.name)}${one.name}`));
});

test("tints an organization's mark the same at the top and on its tabs", async () => {
  await show(stubCore({ ...organizationsOf(orgs, "o1") }));
  toMenu("Teams");

  const tint = orgColor("o1").split(" ")[0]!;
  const top = screen.getByRole("button", { name: "Acme home" });
  expect(top.firstElementChild?.className).toContain(tint);
  const tab = screen.getByRole("tab", { name: "Acme · Teams" });
  expect(tab.firstElementChild?.className).toContain(tint);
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
  const before = tabs();

  toOrg("Globex");

  await screen.findByRole("button", { name: "Globex home" });
  expect(chooseOrganization).toHaveBeenCalledWith("o2");
  expect(rows()).toEqual([...upper, ...lower]);
  expect(tabs()).toEqual(before);
  // The screen is Acme's still, so Globex's Cowork row is not marked.
  expect(row("Cowork").getAttribute("aria-current")).toBeNull();

  // A tab of an organization's screen, selected while another is
  // chosen, chooses nothing and marks no row of the menu.
  toMenu("Cowork");
  openInNewTab("My bots");
  toOrg("Acme");
  await screen.findByRole("button", { name: "Acme home" });
  chooseOrganization.mockClear();
  fireEvent.click(screen.getByRole("tab", { name: "Globex · Cowork" }));
  expect(row("Cowork").getAttribute("aria-current")).toBeNull();
  expect(chooseOrganization).not.toHaveBeenCalled();
});

test("opens a screen of the person's own without changing the chosen organization", async () => {
  const chooseOrganization = vi.fn(async () => {});
  await show(stubCore({ ...organizationsOf(orgs, "o1"), chooseOrganization }));

  toMenu("My documents");

  expect(tabs().at(-1)).toEqual(["sMy documents", "true"]);
  expect(chooseOrganization).not.toHaveBeenCalled();
});

test("lists the organization's bots and its people under Teams", async () => {
  await show(stubCore({ ...organizationsOf(orgs, "o1", "member") }));

  toMenu("Teams");
  await toTeamsList("People");
  expect(
    await screen.findByRole("heading", { level: 1, name: "Your membership" }),
  ).toBeDefined();
  expect(tabs().at(-1)).toEqual(["ATeams", "true"]);
});

test("shows a member the products under Manage, and no list", async () => {
  await show(stubCore({ ...organizationsOf(orgs, "o1", "member") }));

  toMenu("Manage");

  expect(
    await screen.findByRole("heading", { level: 1, name: "Products" }),
  ).toBeDefined();
  expect(row("Manage").hasAttribute("aria-expanded")).toBe(false);
});

test("shows no sections of Manage while the role is unread, or when it could not be read", async () => {
  for (const organizationRole of [
    () => new Promise<string>(() => {}),
    async (): Promise<string> => {
      throw new Error("refused");
    },
  ]) {
    await show(stubCore({ ...organizationsOf(orgs, "o1"), organizationRole }));
    toMenu("Manage");

    expect(screen.queryByRole("navigation", { name: /^Admin of/ })).toBeNull();
    cleanup();
  }
});

test("keeps a chat with this PC's bot in the person's own space, whatever organization is chosen", async () => {
  vi.stubGlobal(
    "IntersectionObserver",
    class {
      observe() {}
      disconnect() {}
    },
  );
  const cards = vi.fn(async () => ({}));
  const fromChat = vi.fn(async () => [
    {
      page: "t1",
      title: "Ship the notes",
      status: "planned",
      stage: "delivered",
      assignee: { id: "ada", name: "Ada", bot: true },
      requestedBy: { id: "owner", name: "Sam", bot: false },
      last: { id: "m1", move: "assign", at: "2026-12-22T09:00:00Z" },
      questions: 0,
      moves: [],
      origin: "chat/m7",
    } as never,
  ]);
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
      conversations: async () => [{ with: "ada", unread: 0, last: said }],
      conversation: async () => [said],
      tasks: { ...taskCalls, fromChat, cards },
    }),
  );
  toMenu("Chat");
  await screen.findByRole("button", { name: /Ship the notes/ });

  toOrg("Globex");
  await screen.findByRole("button", { name: "Globex home" });
  await act(async () => {});

  expect(screen.getByRole("button", { name: /Ship the notes/ })).toBeDefined();
  expect(cards).not.toHaveBeenCalled();
});

test("lands an administrator on the boards that hold what Manage's row counts", async () => {
  await show(
    stubCore({
      ...organizationsOf(orgs, "o1"),
      organizationRole: async () => "admin",
      orgProducts: async () =>
        [{ id: "p1", name: "Shop", openItems: 2 }] as never,
    }),
  );
  await within(spaceMenu()).findByText("2");

  fireEvent.click(within(spaceMenu()).getByRole("button", { name: /^Manage/ }));

  expect(
    await screen.findByRole("heading", { level: 1, name: "Products" }),
  ).toBeDefined();
});

test("says an administrator's role could not be read, and reads it again, showing no screen of either", async () => {
  let fails = true;
  await show(
    stubCore({
      ...organizationsOf(orgs, "o1"),
      organizationRole: async () => {
        if (fails) throw new Error("refused");
        return "admin";
      },
    }),
  );
  toMenu("Manage");

  await screen.findByText("Couldn’t read your role: refused");
  expect(
    screen.queryByRole("heading", { level: 1, name: "Products" }),
  ).toBeNull();

  fails = false;
  click("Try again");

  expect(
    await screen.findByRole("navigation", { name: /^Admin of/ }),
  ).toBeDefined();
});

test("folds a menu's list out under its row and back, the place marked either way", async () => {
  await show(stubCore({ ...organizationsOf(orgs, "o1") }));

  // A screen opened has its list folded out under its row.
  toMenu("My bots");
  const bots = row("My bots");
  expect(bots.getAttribute("aria-current")).toBe("page");
  expect(bots.getAttribute("aria-expanded")).toBe("true");
  // Open, the row is marked as well as folded (UI review round 2, D1).
  expect(bots.className).toContain("bg-sidebar-accent/60");
  // Nothing turns the column into another view to go back from.
  expect(screen.queryByRole("button", { name: /^Back to/ })).toBeNull();

  fireEvent.click(bots);
  expect(bots.getAttribute("aria-expanded")).toBe("false");
  // Folded, the row still says it is where the person is.
  expect(bots.getAttribute("aria-current")).toBe("page");
  expect(bots.className).toContain("bg-sidebar-accent/60");

  toMenu("Cowork");
  expect(row("Cowork").getAttribute("aria-expanded")).toBe("true");
  expect(row("My bots").getAttribute("aria-current")).toBeNull();
  // Cowork's tree is the fold under its row, in the menu.
  expect(
    await within(spaceMenu()).findByRole("navigation", { name: "Acme" }),
  ).toBeDefined();
});

test("gives a menu with no list no fold, and keeps its list on its screen", async () => {
  await show(stubCore({ ...organizationsOf(orgs, "o1") }));

  toMenu("Inbox");

  const inbox = row("Inbox");
  expect(inbox.getAttribute("aria-current")).toBe("page");
  expect(inbox.hasAttribute("aria-expanded")).toBe(false);
  expect(inbox.querySelector("svg.lucide-chevron-right")).toBeNull();
  expect(
    within(screen.getByRole("main")).getByRole("tablist", { name: "Inbox" }),
  ).toBeDefined();
  expect(within(spaceMenu()).queryByRole("tablist")).toBeNull();
});

test("walks the menu by the keys: Up and Down, Right to fold out, Left to fold", async () => {
  await show(stubCore({ ...organizationsOf(orgs, "o1") }));
  toMenu("My bots");

  const bots = row("My bots");
  bots.focus();
  fireEvent.keyDown(bots, { key: "ArrowLeft" });
  expect(bots.getAttribute("aria-expanded")).toBe("false");
  fireEvent.keyDown(bots, { key: "ArrowRight" });
  expect(bots.getAttribute("aria-expanded")).toBe("true");

  // Down goes on into the organization's group, past the rule.
  fireEvent.keyDown(bots, { key: "ArrowDown" });
  expect(document.activeElement).toBe(row("My documents"));
  fireEvent.keyDown(row("My documents"), { key: "ArrowDown" });
  expect(document.activeElement).toBe(row("Teams"));
  fireEvent.keyDown(row("Teams"), { key: "ArrowUp" });
  expect(document.activeElement).toBe(row("My documents"));
  fireEvent.keyDown(row("Teams"), { key: "ArrowRight" });
  expect(tabs()).toEqual([["ATeams", "true"]]);
});

test("opens an organization's home from its name, which gives way to Chat with nothing for today", async () => {
  await show(stubCore({ ...organizationsOf(orgs, "o1") }));

  click("Acme home");

  // Acme has nothing for today, so its home gives way to the chats
  // (ADR-0364, S3·1).
  await waitFor(() => expect(tabs()).toEqual([["sChat", "true"]]));
  const home = screen.getByRole("button", { name: "Acme home" });
  expect(home.getAttribute("aria-current")).toBeNull();
});

test("Cowork's column opens no Documents: its documents are pages there", async () => {
  await show(stubCore({ ...organizationsOf(orgs, "o1") }));

  toMenu("Cowork");

  await within(spaceMenu()).findByRole("navigation", { name: "Acme" });
  expect(screen.queryByRole("button", { name: "Documents" })).toBeNull();
});

// Opens a screen in a tab of its own, from the + of the tabs.
function openInNewTab(name: string) {
  fireEvent.keyDown(screen.getByRole("button", { name: "New tab" }), {
    key: "Enter",
  });
  fireEvent.click(screen.getByRole("menuitem", { name }));
}

test("opens Manage on its sections for an administrator, Products among them", async () => {
  await show(
    stubCore({
      ...organizationsOf(orgs, "o1"),
      organizationRole: async () => "admin",
    }),
  );

  toMenu("Manage");
  const sections = await within(spaceMenu()).findByRole("navigation", {
    name: "Admin of Acme",
  });
  expect(
    screen.getByRole("heading", { level: 1, name: "Overview" }),
  ).toBeDefined();
  fireEvent.click(within(sections).getByRole("button", { name: "Products" }));
  expect(
    await screen.findByRole("heading", { level: 1, name: "Products" }),
  ).toBeDefined();
});

test("opens the Store from the column's foot in an organization's space", async () => {
  await show(stubCore({ ...organizationsOf(orgs, "") }));

  click("Store");

  expect(
    await screen.findByRole("heading", { level: 1, name: "Store" }),
  ).toBeDefined();
  await vi.waitFor(() =>
    expect(
      screen
        .getByRole("button", { name: "Store" })
        .getAttribute("aria-current"),
    ).toBe("true"),
  );
});
test("shows beside Inbox how much waits for the person", async () => {
  const counts = { yours: 3, delivered: 0, doing: 0, waiting: 0, done: 0 };
  await show({
    ...stubCore({ heldComments: async () => [{ id: "c1" }] as never }),
    tasks: {
      ...taskCalls,
      inbox: async () => ({ tasks: [], counts, orgsUnread: false }),
    },
  });

  // Three tasks and a held comment.
  expect(
    (await screen.findByText("4 waiting for you")).previousSibling?.textContent,
  ).toBe("4");
});

test("keeps the Store at the foot with no organization", async () => {
  await show();

  click("Store");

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
  // The organization's screens are under Teams and Manage.
  expect(
    screen.queryByRole("group", { name: "Organization · Acme" }),
  ).toBeNull();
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

test("opens a menu's screen in the tab shown, and a new tab only where asked", async () => {
  await show(stubCore({ ...organizationsOf(orgs, "o1") }));
  toMenu("My bots");
  expect(tabs()).toEqual([["sMy bots", "true"]]);

  toMenu("Cowork");
  expect(tabs()).toEqual([["ACowork", "true"]]);

  openInNewTab("My bots");
  expect(tabs()).toEqual([
    ["ACowork", "false"],
    ["sMy bots", "true"],
  ]);
});

test("keeps each screen opened in a tab, and closes it", async () => {
  await show(stubCore({ ...organizationsOf(orgs, "o1") }));

  toMenu("My bots");
  expect(tabs()).toEqual([["sMy bots", "true"]]);
  expect(screen.queryByRole("button", { name: /^Close/ })).toBeNull();

  fireEvent.keyDown(screen.getByRole("button", { name: "New tab" }), {
    key: "Enter",
  });
  fireEvent.click(await screen.findByRole("menuitem", { name: "Cowork" }));

  expect(tabs()).toEqual([
    ["sMy bots", "false"],
    ["ACowork", "true"],
  ]);

  fireEvent.click(screen.getByRole("tab", { name: /My bots/ }));
  expect(tabs()[0]).toEqual(["sMy bots", "true"]);

  click("Close My bots");
  expect(tabs()).toEqual([["ACowork", "true"]]);
  await vi.waitFor(() =>
    expect(row("Cowork").getAttribute("aria-current")).toBe("page"),
  );
});

test("Ctrl+T shows the screens a tab can open, and Ctrl+W closes the tab shown but not the last", async () => {
  await show(stubCore({ ...organizationsOf(orgs, "o1") }));
  toMenu("My bots");
  expect(tabs()).toEqual([["sMy bots", "true"]]);

  // The last tab stays open.
  fireEvent.keyDown(window, { key: "w", ctrlKey: true });
  expect(tabs()).toEqual([["sMy bots", "true"]]);

  const typed = new KeyboardEvent("keydown", {
    key: "t",
    ctrlKey: true,
    cancelable: true,
  });
  act(() => {
    window.dispatchEvent(typed);
  });
  // The window's own new tab is kept from running.
  expect(typed.defaultPrevented).toBe(true);
  fireEvent.click(await screen.findByRole("menuitem", { name: "Cowork" }));
  expect(tabs()).toEqual([
    ["sMy bots", "false"],
    ["ACowork", "true"],
  ]);

  fireEvent.keyDown(window, { key: "w", ctrlKey: true });
  expect(tabs()).toEqual([["sMy bots", "true"]]);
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
    ["Teams", "false"],
    ["Cowork", "false"],
    ["Manage", "false"],
    ["HomeCowork", "false"],
    ["New pageCowork", "false"],
    ["New chat roomCowork", "false"],
    ["New scheduleCowork", "false"],
    ["New canvasCowork", "false"],
    ["TrashCowork", "false"],
    ["New tabCtrl+T", "false"],
    ["Close tabCtrl+W", "false"],
  ]);

  fireEvent.click(within(palette()).getByRole("option", { name: "Cowork" }));
  expect(screen.queryByRole("dialog")).toBeNull();
  expect(tabs()).toEqual([["ACowork", "true"]]);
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

  fireEvent.click(screen.getByRole("button", { name: /^Find/ }));
  await screen.findByRole("dialog", { name: /Find a page/ });
  await vi.waitFor(() => {
    typeIn("ro");
    expect(options()).toEqual([
      ["RoadmapCowork", "true"],
      ["Rowan KimPeople", "false"],
      ["ProfileSettings", "false"],
      ["Groups on this PCSettings", "false"],
      ["ProductsManage", "false"],
      ["New chat roomCowork", "false"],
    ]);
  });
  // A drawer is no page, so it is not found as one.
  typeIn("plans");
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
  expect(tabs()).toEqual([["ACowork", "true"]]);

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
test("moves between the tabs by the arrows, Home and End, with only the shown one in the tab order", async () => {
  await show(stubCore({ ...organizationsOf(orgs, "o1", "member") }));
  toMenu("My bots");
  openInNewTab("Cowork");
  openInNewTab("Manage");
  await screen.findByRole("heading", { level: 1, name: "Products" });

  const tab = (name: RegExp) => screen.getByRole("tab", { name });
  expect(tab(/Manage/).getAttribute("tabindex")).toBe("0");
  expect(tab(/My bots/).getAttribute("tabindex")).toBe("-1");
  expect(tab(/Manage/).getAttribute("aria-controls")).toBe("screen");
  expect(screen.getByRole("tabpanel").getAttribute("aria-labelledby")).toBe(
    tab(/Manage/).id,
  );

  fireEvent.keyDown(tab(/Manage/), { key: "ArrowRight" });
  await vi.waitFor(() =>
    expect(tab(/My bots/).getAttribute("aria-selected")).toBe("true"),
  );
  expect(document.activeElement).toBe(tab(/My bots/));

  fireEvent.keyDown(tab(/My bots/), { key: "End" });
  await vi.waitFor(() =>
    expect(tab(/Manage/).getAttribute("aria-selected")).toBe("true"),
  );
  fireEvent.keyDown(tab(/Manage/), { key: "Home" });
  await vi.waitFor(() =>
    expect(tab(/My bots/).getAttribute("aria-selected")).toBe("true"),
  );
  fireEvent.keyDown(tab(/My bots/), { key: "ArrowLeft" });
  await vi.waitFor(() =>
    expect(tab(/Manage/).getAttribute("aria-selected")).toBe("true"),
  );

  fireEvent.keyDown(tab(/Manage/), { key: "Delete" });
  expect(screen.queryByRole("tab", { name: /Manage/ })).toBeNull();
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
  expect(tabs()).toEqual([["sChat", "true"]]);
  expect(screen.queryByRole("dialog")).toBeNull();
});

test("words the column, the menu and the tabs in Korean", async () => {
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

  expect(screen.getByRole("button", { name: "Acme 홈" })).toBeDefined();
  expect(screen.getByRole("button", { name: "조직 바꾸기" })).toBeDefined();
  expect(screen.getByRole("button", { name: /^찾기/ })).toBeDefined();
  expect(screen.getByRole("button", { name: "스토어" })).toBeDefined();
  expect(screen.getByRole("button", { name: "설정" })).toBeDefined();
  expect(screen.getByRole("tablist", { name: "열린 화면" })).toBeDefined();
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
    "팀",
    "Cowork",
    "관리",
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
  await show(searched());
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

  toMenu("My bots");
  toMenu("Cowork");

  await vi.waitFor(() => expect(roadmap()).not.toBeNull());
  expect(roadmap()?.getAttribute("aria-current")).toBeNull();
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

test("Cowork's row makes a page, and its menu goes home and to the trash", async () => {
  await show(searched());
  toMenu("Cowork");
  const tree = () => within(spaceMenu()).findByRole("tree");
  await tree();

  fireEvent.click(screen.getByRole("button", { name: "New page" }));
  await screen.findByRole("textbox", { name: "Title" });

  const choose = async (name: string) => {
    const [more] = within(spaceMenu()).getAllByRole("button", {
      name: "More",
    });
    fireEvent.keyDown(more!, { key: "Enter" });
    fireEvent.click(await screen.findByRole("menuitem", { name }));
  };
  await choose("Home");
  expect(await screen.findByText("My schedule")).toBeDefined();
  await choose("Trash");
  expect(await screen.findByText("The trash is empty")).toBeDefined();
});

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

test("says an administrator's role could not be read where the core never answers", async () => {
  vi.useFakeTimers({ shouldAdvanceTime: true });
  await show(
    stubCore({
      ...organizationsOf(orgs, "o1"),
      organizationRole: () => new Promise<string>(() => {}),
    }),
  );
  toMenu("Manage");

  await act(() => vi.advanceTimersByTimeAsync(TASK_WAIT));

  expect(
    screen.getByText("Couldn’t read your role: no answer in time"),
  ).toBeDefined();
  expect(screen.getByRole("button", { name: "Try again" })).toBeDefined();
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
      { id: "t1", grn: "grn:o1/iam/group/t1", name: "Core", parent: "" },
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

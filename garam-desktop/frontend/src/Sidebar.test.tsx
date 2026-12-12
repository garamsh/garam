import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  within,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { stubLocalStorage } from "@garam/design/testing/storage";

import { Origin } from "../bindings/github.com/garamsh/garam/bot/api/daemon/v1alpha1";
import { App } from "./App";
import { DocumentFormat, ItemState, Kind } from "./hub";
import { type Bot, Fault, ListingState } from "./place";
import { parsePrefs } from "./sidebarPrefs";
import { stubCore } from "./stubCore";
import { organizationsOf } from "./stubOrganization";

stubLocalStorage();

afterEach(() => {
  cleanup();
  vi.useRealTimers();
  localStorage.clear();
});

const bot = (name: string): Bot => ({
  name,
  owner: "",
  origin: Origin.OriginFile,
  revision: "",
  role: "",
  stopped: false,
  stopping: false,
  activity: { finished: [] },
  available: {
    status: "True",
    reason: "Available",
    since: "2026-12-11T10:00:00Z",
  },
  fault: Fault.NoFault,
});

const orgs = [
  { id: "o1", name: "Acme" },
  { id: "o2", name: "Globex" },
];

// The app, once it has read who is signed in.
async function show(core = stubCore()) {
  render(<App core={core} />);
  await screen.findByRole("button", { name: "Account" });
  await act(async () => {});
}

const main = () => screen.getByRole("navigation", { name: "Main" });
const click = (name: string | RegExp) =>
  fireEvent.click(screen.getByRole("button", { name }));

const menu = () =>
  within(within(main()).getByRole("group", { name: "Menu" }))
    .getAllByRole("button")
    .map((button) => button.textContent);

const sections = (group: string) =>
  within(screen.getByRole("group", { name: group }))
    .getAllByRole("button")
    .map((button) => button.textContent);

const openMenu = (name: string | RegExp) =>
  fireEvent.keyDown(screen.getByRole("button", { name }), { key: "Enter" });

test("switches the organization from the first row", async () => {
  await show(stubCore({ ...organizationsOf(orgs, "o1") }));

  openMenu("Organization: Acme");
  expect(
    (await screen.findAllByRole("menuitem")).map((item) => item.textContent),
  ).toEqual([
    "AAcme",
    "GGlobex",
    "This PC only",
    "Organization settings",
    "Join or create an organization",
  ]);
  fireEvent.click(screen.getByRole("menuitem", { name: "Globex" }));
  await screen.findByRole("button", { name: "Organization: Globex" });
  openMenu("Organization: Globex");
  fireEvent.click(
    await screen.findByRole("menuitem", { name: "Organization settings" }),
  );

  expect(
    await screen.findByRole("group", { name: "Organization · Globex" }),
  ).toBeDefined();
  expect(
    await screen.findByRole("heading", { level: 1, name: "This PC here" }),
  ).toBeDefined();
});

const settingsGroups = () =>
  within(screen.getByRole("navigation", { name: "Settings" })).getAllByRole(
    "group",
  );

test("keeps Settings in two groups, with every screen in one", async () => {
  await show(stubCore({ ...organizationsOf(orgs, "o1") }));

  click("Settings");

  await screen.findByRole("button", { name: "Groups and leads" });
  expect(sections("Organization · Acme")).toEqual([
    "This PC here",
    "Members",
    "Groups and leads",
    "Permissions",
    "Computers",
  ]);
  expect(sections("This PC")).toEqual([
    "Connectors",
    "Secrets",
    "Automations",
    "Where bots work",
    "Bot-to-bot limits",
    "Advanced",
  ]);
  for (const section of [
    "Connectors",
    "Secrets",
    "Automations",
    "Where bots work",
    "Bot-to-bot limits",
    "This PC here",
    "Groups and leads",
  ]) {
    click(section);
    expect(
      await screen.findByRole("heading", { level: 1, name: section }),
    ).toBeDefined();
  }
});

test("has the Store last in the menu, with the products in it", async () => {
  await show(stubCore({ ...organizationsOf(orgs, "o1") }));
  expect(menu()).toEqual(["Chat", "Documents", "Bots", "Inbox", "Store"]);

  click("Store");

  expect(
    await screen.findByRole("heading", { level: 1, name: "Store" }),
  ).toBeDefined();
  expect(screen.getByRole("button", { name: "New product" })).toBeDefined();
});

test("has no Store, products or groups with This PC only", async () => {
  await show(stubCore({ ...organizationsOf(orgs, "o1") }));
  click("Store");

  openMenu("Organization: Acme");
  fireEvent.click(
    await screen.findByRole("menuitem", { name: "This PC only" }),
  );
  await screen.findByRole("button", { name: "Organization: This PC only" });

  // Where the Store was, this PC's bots are.
  expect(menu()).toEqual(["Chat", "Documents", "Bots", "Inbox"]);
  expect(screen.queryByRole("button", { name: "New product" })).toBeNull();
  openMenu("Organization: This PC only");
  expect(
    (await screen.findAllByRole("menuitem")).map((item) => item.textContent),
  ).toEqual([
    "AAcme",
    "GGlobex",
    "This PC only",
    "Join or create an organization",
  ]);
  fireEvent.keyDown(screen.getByRole("menu"), { key: "Escape" });

  click("Settings");
  expect(settingsGroups()).toHaveLength(3);
  expect(sections("Me")).toEqual([
    "Profile",
    "AI accounts",
    "Notifications",
    "Look and language",
  ]);
  expect(sections("Organization")).toEqual(["Join / Create"]);
  expect(sections("This PC")).toEqual([
    "Connectors",
    "Secrets",
    "Automations",
    "Where bots work",
    "Bot-to-bot limits",
    "Advanced",
  ]);
  expect(
    await screen.findByRole("heading", { level: 1, name: "Join / Create" }),
  ).toBeDefined();
});

test("moves the Store with the rest of the menu", async () => {
  await show(stubCore({ ...organizationsOf(orgs, "o1") }));

  click("Edit menu");
  click("Move Store up");
  click("Hide Documents");
  click("Done");

  expect(menu()).toEqual(["Chat", "Bots", "Store", "Inbox"]);
});

test("keeps nothing under another name while who is signed in is unread", async () => {
  vi.useFakeTimers();
  const kept = JSON.stringify([{ kind: "bot", id: "helper", name: "helper" }]);
  localStorage.setItem("garam-desktop:user:sam:stars", kept);
  const me = vi
    .fn(async () => ({ name: "sam", orgs: [] }))
    .mockRejectedValueOnce(new Error("offline"));
  render(<App core={stubCore({ me })} />);
  await act(() => vi.advanceTimersByTimeAsync(0));

  expect(screen.getByRole("alert").textContent).toBe(
    "Couldn’t read who is signed in: offline",
  );
  click("Hide sidebar");
  click("Show sidebar");
  for (const unknown of ["local", "user:sam"])
    expect(localStorage.getItem(`garam-desktop:${unknown}:sidebar`)).toBeNull();

  await act(() => vi.advanceTimersByTimeAsync(5_000));

  expect(screen.queryByRole("alert")).toBeNull();
  expect(screen.getByRole("list", { name: "Starred" }).textContent).toBe(
    "helperBot",
  );
});

const waiting = {
  id: "i1",
  product: "p1",
  process: "a",
  parent: "",
  title: "Launch",
  content: "",
  state: ItemState.StateOpen,
  subItems: null,
  changedAt: "2026-12-11T10:00:00Z",
};
test("reads out what waits in the collapsed rail", async () => {
  await show(
    stubCore({
      ...organizationsOf(orgs, "o1"),
      items: async () => [waiting],
    }),
  );

  dragTo(149);

  await within(main()).findByLabelText("1 waiting for you");
  expect(
    within(main()).getByRole("button", {
      name: /^Store\s*1 waiting for you$/,
    }),
  ).toBeDefined();
});

test("keeps a hidden Store in the menu while something waits in it", async () => {
  let items = [waiting];
  await show(
    stubCore({
      ...organizationsOf(orgs, "o1"),
      items: async () => items,
    }),
  );
  await within(main()).findByLabelText("1 waiting for you");

  click("Edit menu");
  click("Hide Store");
  click("Done");

  expect(menu()).toContain("Store1");
  expect(screen.getByRole("button", { name: "Edit menu" })).toBeDefined();

  items = [];
  cleanup();
  await show(
    stubCore({
      ...organizationsOf(orgs, "o1"),
      items: async () => items,
    }),
  );
  expect(menu()).toEqual(["Chat", "Documents", "Bots", "Inbox"]);
});

test("reorders and hides menu items, and keeps that for the user", async () => {
  await show();

  click("Edit menu");
  click("Move Inbox up");
  click("Hide Documents");
  expect(screen.getByText("1 hidden")).toBeDefined();
  click("Done");

  expect(menu()).toEqual(["Chat", "Inbox", "Bots"]);
  expect(
    screen.getByRole("button", { name: "Edit menu · 1 hidden" }),
  ).toBeDefined();

  cleanup();
  await show();
  expect(menu()).toEqual(["Chat", "Inbox", "Bots"]);

  cleanup();
  await show(stubCore({ me: async () => ({ name: "kim", orgs: [] }) }));
  expect(menu()).toEqual(["Chat", "Documents", "Bots", "Inbox"]);
});

test("reorders by dragging, and Reset brings the menu back", async () => {
  await show();
  click("Edit menu");
  const items = () =>
    within(screen.getByRole("list", { name: "Menu items" })).getAllByRole(
      "listitem",
    );

  fireEvent.dragStart(items()[3]);
  fireEvent.drop(items()[0]);

  expect(items().map((item) => item.textContent)).toEqual([
    "Inbox",
    "Chat",
    "Documents",
    "Bots",
  ]);

  click("Hide Chat");
  click("Reset");
  click("Done");

  expect(menu()).toEqual(["Chat", "Documents", "Bots", "Inbox"]);
});

const edge = () => screen.getByRole("separator", { name: "Resize sidebar" });
const width = () => main().style.width;
const arrow = (key: "ArrowLeft" | "ArrowRight") =>
  fireEvent.keyDown(edge(), { key });
const dragTo = (x: number) => {
  fireEvent.pointerDown(edge());
  fireEvent.pointerMove(window, { clientX: x });
  fireEvent.pointerUp(window);
};

test("resizes by dragging between its bounds, and resets on a double click", async () => {
  await show();
  expect(width()).toBe("248px");

  dragTo(300);
  expect(width()).toBe("300px");
  dragTo(900);
  expect(width()).toBe("360px");
  dragTo(160);
  expect(width()).toBe("200px");
  fireEvent.doubleClick(edge());
  expect(width()).toBe("248px");
});

test("moves 16px with an arrow key", async () => {
  await show();

  arrow("ArrowRight");
  expect(width()).toBe("264px");
  arrow("ArrowLeft");
  arrow("ArrowLeft");
  expect(width()).toBe("232px");
});

test("collapses to the icon rail when dragged below 150px, and stays so", async () => {
  await show();

  dragTo(149);

  expect(width()).toBe("64px");
  for (const name of [
    "Expand sidebar",
    "Chat",
    "Documents",
    "Bots",
    "Inbox",
    "Starred",
    "Settings",
    "Account",
  ])
    expect(within(main()).getByRole("button", { name })).toBeDefined();

  cleanup();
  await show();
  expect(width()).toBe("64px");
  click("Expand sidebar");
  expect(width()).toBe("248px");
});

test("hides and shows the sidebar with Ctrl+B", async () => {
  await show();

  fireEvent.keyDown(window, { key: "b", ctrlKey: true });
  expect(screen.queryByRole("navigation", { name: "Main" })).toBeNull();
  fireEvent.keyDown(window, { key: "b", ctrlKey: true });
  expect(main()).toBeDefined();

  click("Hide sidebar");
  click("Show sidebar");
  expect(main()).toBeDefined();
});

test("keeps a starred chat in a group that collapses", async () => {
  const ada = {
    id: "ada",
    kind: Kind.KindBot,
    name: "Ada",
    role: "",
    soul: "",
    look: "",
  };
  await show(stubCore({ participants: async () => [ada] }));
  const hint = "Star a chat, document or bot to keep it here.";
  expect(screen.getByText(hint)).toBeDefined();

  fireEvent.click(within(main()).getByRole("button", { name: "Chat" }));
  await screen.findByRole("heading", { level: 1, name: "Ada" });
  click("Star");

  const starred = () => screen.getByRole("list", { name: "Starred" });
  expect(starred().textContent).toBe("AdaChat");
  expect(screen.queryByText(hint)).toBeNull();

  click("Bots");
  fireEvent.click(within(starred()).getByRole("button", { name: /^Ada/ }));
  expect(
    await screen.findByRole("heading", { level: 1, name: "Ada" }),
  ).toBeDefined();

  click("Starred");
  expect(screen.queryByRole("list", { name: "Starred" })).toBeNull();
  click("Starred");

  click("Unstar Ada");
  expect(screen.getByText(hint)).toBeDefined();
});

test("reads what an older build stored, or nothing, as the defaults", () => {
  expect(parsePrefs({ order: ["inbox", "gone"], width: 5000 })).toMatchObject({
    order: ["inbox", "chat", "documents", "bots", "store"],
    hidden: [],
    width: 360,
    collapsed: false,
    starredOpen: true,
  });
});

test("stars a bot and a document from their headers, and opens them again", async () => {
  const plan = {
    id: "d1",
    title: "Plan",
    description: "",
    format: DocumentFormat.FormatText,
    folder: "",
    author: "owner",
    editor: "owner",
    version: 1,
    createdAt: "2026-12-11T10:00:00Z",
    changedAt: "2026-12-11T10:00:00Z",
  };
  await show(
    stubCore({
      listBots: async () => ({
        state: ListingState.ListingRead,
        bots: [bot("helper")],
        detail: "",
        user: "",
        daemonOlder: false,
      }),
      documents: async () => [plan],
      document: async () => ({ ...plan, content: "Ship it" }),
    }),
  );

  click("Bots");
  fireEvent.click(await screen.findByRole("button", { name: /^helper/ }));
  click("Star");
  click("Documents");
  fireEvent.click(await screen.findByRole("button", { name: /^Plan/ }));
  fireEvent.click(await screen.findByRole("button", { name: "Star" }));

  const starred = () => screen.getByRole("list", { name: "Starred" });
  expect(starred().textContent).toBe("helperBotPlanDoc");

  click("Chat");
  fireEvent.click(within(starred()).getByRole("button", { name: /^helper/ }));
  expect(
    await screen.findByRole("heading", { level: 1, name: "helper" }),
  ).toBeDefined();
  fireEvent.click(within(starred()).getByRole("button", { name: /^Plan/ }));
  expect(await screen.findByText("Ship it")).toBeDefined();
});

test("keeps the stars of a person who changes their name", async () => {
  const kept = JSON.stringify([{ kind: "bot", id: "helper", name: "helper" }]);
  localStorage.setItem("garam-desktop:user:sam:stars", kept);
  const rename = vi.fn(async (name: string) => name.trim());
  await show(stubCore({ rename }));
  click("Settings");
  click("Profile");

  click("Change");
  fireEvent.change(screen.getByLabelText("Name"), {
    target: { value: " Sam L. " },
  });
  click("Save");

  expect(await screen.findAllByText("Sam L.")).not.toHaveLength(0);
  expect(rename).toHaveBeenCalledWith(" Sam L. ");
  expect(localStorage.getItem("garam-desktop:user:Sam L.:stars")).toBe(kept);
  expect(localStorage.getItem("garam-desktop:user:sam:stars")).toBeNull();
});

import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  within,
} from "@testing-library/react";
import { afterEach, expect, test } from "vitest";

import { Origin } from "../bindings/github.com/garamsh/garam/bot/api/daemon/v1alpha1";
import { App } from "./App";
import { DocumentFormat, Kind } from "./hub";
import { type Bot, Fault, ListingState } from "./place";
import { parsePrefs } from "./sidebarPrefs";
import { stubCore } from "./stubCore";

afterEach(() => {
  cleanup();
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
  within(main())
    .getAllByRole("button")
    .map((button) => button.textContent)
    .filter((text) => /^(Chat|Documents|Bots|Inbox)$/.test(text ?? ""));

const openMenu = (name: string | RegExp) =>
  fireEvent.keyDown(screen.getByRole("button", { name }), { key: "Enter" });

test("switches the organization from the first row", async () => {
  await show(stubCore({ me: async () => ({ name: "sam", orgs }) }));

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
  openMenu("Organization: Globex");
  fireEvent.click(
    await screen.findByRole("menuitem", { name: "Organization settings" }),
  );

  expect(
    screen.getByRole("group", { name: "Organization · Globex" }),
  ).toBeDefined();
  expect(
    screen.getByRole("heading", { level: 1, name: "This PC here" }),
  ).toBeDefined();
});

test("keeps Settings in three groups, with every moved screen in one", async () => {
  await show(stubCore({ me: async () => ({ name: "sam", orgs }) }));

  click("Settings");

  const sections = (group: string) =>
    within(screen.getByRole("group", { name: group }))
      .getAllByRole("button")
      .map((button) => button.textContent);
  expect(sections("sam")).toEqual([
    "Profile",
    "AI accounts",
    "Notifications",
    "Look and language",
  ]);
  expect(sections("Organization · Acme")).toEqual([
    "This PC here",
    "Members",
    "Groups and leads",
    "Products",
    "Permissions",
    "Computers",
  ]);
  expect(sections("This PC")).toEqual([
    "Workspaces",
    "Connectors",
    "Automations",
    "Bot-to-bot limits",
    "Advanced",
  ]);
  for (const [section, heading] of [
    ["Profile", "Profile"],
    ["Groups and leads", "Groups"],
    ["Products", "Products"],
    ["Connectors", "Connectors"],
    ["Automations", "Automations"],
    ["Bot-to-bot limits", "Bot-to-bot limits"],
  ]) {
    click(section);
    expect(await screen.findByRole("heading", { name: heading })).toBeDefined();
  }
});

test("offers joining, and still the hub's screens, with no organization", async () => {
  await show();

  openMenu("Organization: This PC only");
  fireEvent.click(
    await screen.findByRole("menuitem", {
      name: "Join or create an organization",
    }),
  );

  expect(
    screen.getByRole("heading", { level: 1, name: "Join or create" }),
  ).toBeDefined();
  expect(
    within(screen.getByRole("group", { name: "This PC only" }))
      .getAllByRole("button")
      .map((button) => button.textContent),
  ).toEqual(["Join or create", "Groups and leads", "Products"]);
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
  };
  await show(stubCore({ participants: async () => [ada] }));
  const hint = "Star a chat, document or bot to keep it here.";
  expect(screen.getByText(hint)).toBeDefined();

  click("Chat");
  fireEvent.click(await screen.findByRole("button", { name: /Ada/ }));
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
    order: ["inbox", "chat", "documents", "bots"],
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
    author: "owner",
    editor: "owner",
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

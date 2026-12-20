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

import { App } from "./App";
import { LanguageProvider } from "./i18n";
import { Kind, type Participant } from "./hub";
import { toMenu } from "./shellTesting";
import { stubCore } from "./stubCore";
import { organizationsOf } from "./stubOrganization";

stubLocalStorage();

afterEach(() => {
  cleanup();
  localStorage.clear();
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

const rail = () => screen.getByRole("navigation", { name: "Main" });
const click = (name: string | RegExp) =>
  fireEvent.click(screen.getByRole("button", { name }));
const items = (name: string) =>
  within(screen.getByRole("list", { name }))
    .getAllByRole("button")
    .map((button) => button.textContent);
const tabs = () =>
  within(screen.getByRole("tablist", { name: "Open screens" }))
    .getAllByRole("tab")
    .map((tab) => [tab.textContent, tab.getAttribute("aria-selected")]);

test("lists the person's space and each organization on the rail, the one shown marked", async () => {
  await show(stubCore({ ...organizationsOf(orgs, "o1") }));

  expect(
    within(screen.getByRole("list", { name: "Spaces" }))
      .getAllByRole("button")
      .map((button) => button.getAttribute("aria-label")),
  ).toEqual(["You", "Acme", "Globex"]);
  await vi.waitFor(() =>
    expect(
      within(rail())
        .getByRole("button", { name: "Acme" })
        .getAttribute("aria-current"),
    ).toBe("true"),
  );
  expect(
    within(rail()).getByRole("button", { name: "You" }).ariaCurrent,
  ).toBeNull();
});

test("switches the space from the rail and shows its menu", async () => {
  await show(stubCore({ ...organizationsOf(orgs, "o1") }));

  click("Globex");

  expect(
    await screen.findByRole("list", { name: "Globex menu" }),
  ).toBeDefined();
  expect(items("Globex menu")).toEqual([
    "Cowork",
    "Products",
    "Bots",
    "People",
  ]);
  expect(screen.getByRole("button", { name: "Admin" })).toBeDefined();

  click("You");

  expect(await screen.findByRole("list", { name: "You menu" })).toBeDefined();
  expect(items("You menu")).toEqual(["Chat", "Inbox", "Cowork", "Bots"]);
});

test("lists People and no Admin to a member, and People shows their membership", async () => {
  await show(stubCore({ ...organizationsOf(orgs, "o1", "member") }));

  click("Back to the Acme menu");
  expect(items("Acme menu")).toEqual(["Cowork", "Products", "Bots", "People"]);
  expect(screen.queryByRole("button", { name: "Admin" })).toBeNull();

  toMenu("People");
  expect(
    await screen.findByRole("heading", { level: 1, name: "Your membership" }),
  ).toBeDefined();
  expect(tabs().at(-1)).toEqual(["AAcme · People", "true"]);
});

test("lists no Admin while the role is unread, or when it could not be read", async () => {
  await show(
    stubCore({
      ...organizationsOf(orgs, "o1"),
      organizationRole: () => new Promise<string>(() => {}),
    }),
  );
  click("Back to the Acme menu");
  expect(screen.queryByRole("button", { name: "Admin" })).toBeNull();
  cleanup();

  await show(
    stubCore({
      ...organizationsOf(orgs, "o1"),
      organizationRole: async () => {
        throw new Error("refused");
      },
    }),
  );
  click("Back to the Acme menu");
  expect(screen.queryByRole("button", { name: "Admin" })).toBeNull();
});

test("drills down into a menu's list and back to the menu", async () => {
  await show(stubCore({ ...organizationsOf(orgs, "o1") }));

  // The first screen is opened, with its name above its list.
  expect(screen.getByRole("heading", { level: 2, name: "Bots" })).toBeDefined();
  expect(screen.queryByRole("list", { name: "Acme menu" })).toBeNull();

  click("Back to the Acme menu");
  expect(
    within(screen.getByRole("list", { name: "Acme menu" })).getByRole(
      "button",
      { name: "Bots" },
    ).ariaCurrent,
  ).toBe("page");

  toMenu("Cowork");
  expect(
    screen.getByRole("heading", { level: 2, name: "Cowork" }),
  ).toBeDefined();
  expect(screen.queryByRole("list", { name: "Acme menu" })).toBeNull();
});

test("opens a space on its first menu: Chat for the person, Cowork for an organization", async () => {
  await show(stubCore({ ...organizationsOf(orgs, "o1") }));

  click("Globex");
  await screen.findByRole("list", { name: "Globex menu" });
  expect(tabs().at(-1)).toEqual(["GGlobex · Cowork", "true"]);

  click("You");
  await screen.findByRole("list", { name: "You menu" });
  expect(tabs().at(-1)?.[1]).toBe("true");
  expect(tabs().at(-1)?.[0]).toMatch(/^.Chat$/);
});

test("Cowork's column opens no Documents: its documents are pages there", async () => {
  await show(stubCore({ ...organizationsOf(orgs, "o1") }));

  toMenu("Cowork");

  await screen.findByRole("heading", { level: 2, name: "Cowork" });
  expect(screen.queryByRole("button", { name: "Documents" })).toBeNull();
});

// Opens a screen in a tab of its own, from the + of the tabs.
function openInNewTab(name: string) {
  fireEvent.keyDown(screen.getByRole("button", { name: "New tab" }), {
    key: "Enter",
  });
  fireEvent.click(screen.getByRole("menuitem", { name }));
}

test("opens Products, People and Admin on their screens", async () => {
  await show(
    stubCore({
      ...organizationsOf(orgs, "o1"),
      organizationRole: async () => "admin",
    }),
  );

  toMenu("Products");
  expect(
    await screen.findByRole("heading", { level: 1, name: "Products" }),
  ).toBeDefined();

  toMenu("People");
  expect(
    await screen.findByRole("heading", { level: 1, name: "Your membership" }),
  ).toBeDefined();

  toMenu("Admin");
  expect(
    await screen.findByRole("heading", { level: 1, name: "Acme" }),
  ).toBeDefined();
});

test("opens the Store from the rail in an organization's space", async () => {
  await show(stubCore({ ...organizationsOf(orgs, "") }));

  click("Store");

  expect(
    await screen.findByRole("heading", { level: 1, name: "Store" }),
  ).toBeDefined();
  await vi.waitFor(() =>
    expect(
      within(rail())
        .getByRole("button", { name: "Store" })
        .getAttribute("aria-current"),
    ).toBe("true"),
  );
});

test("keeps the Store on the rail with no organization", async () => {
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
    await screen.findByRole("heading", { level: 2, name: "Settings" }),
  ).toBeDefined();
  expect(
    await screen.findByRole("heading", { level: 1, name: "Profile" }),
  ).toBeDefined();
  // The organization's screens are the space's People and Admin.
  expect(
    screen.queryByRole("group", { name: "Organization · Acme" }),
  ).toBeNull();
});

test("offers joining an organization from the + of the rail", async () => {
  await show(stubCore({ ...organizationsOf(orgs, "") }));

  click("Join or create an organization");

  expect(
    await screen.findByRole("heading", { level: 1, name: "Advanced" }),
  ).toBeDefined();
  expect(
    screen.getByRole("heading", { level: 2, name: "Join / Create" }),
  ).toBeDefined();
});

test("opens a menu's screen in the tab shown, and a new tab only where asked", async () => {
  await show(stubCore({ ...organizationsOf(orgs, "o1") }));
  expect(tabs()).toEqual([["AAcme · Bots", "true"]]);

  toMenu("Cowork");
  expect(tabs()).toEqual([["AAcme · Cowork", "true"]]);

  openInNewTab("Bots");
  expect(tabs()).toEqual([
    ["AAcme · Cowork", "false"],
    ["AAcme · Bots", "true"],
  ]);
});

test("keeps each screen opened in a tab, and closes it", async () => {
  await show(stubCore({ ...organizationsOf(orgs, "o1") }));

  expect(tabs()).toEqual([["AAcme · Bots", "true"]]);
  expect(screen.queryByRole("button", { name: /^Close/ })).toBeNull();

  fireEvent.keyDown(screen.getByRole("button", { name: "New tab" }), {
    key: "Enter",
  });
  fireEvent.click(await screen.findByRole("menuitem", { name: "Cowork" }));

  expect(tabs()).toEqual([
    ["AAcme · Bots", "false"],
    ["AAcme · Cowork", "true"],
  ]);

  fireEvent.click(screen.getByRole("tab", { name: /Bots/ }));
  expect(tabs()[0]).toEqual(["AAcme · Bots", "true"]);

  click("Close Acme · Bots");
  expect(tabs()).toEqual([["AAcme · Cowork", "true"]]);
  expect(
    await screen.findByRole("heading", { level: 2, name: "Cowork" }),
  ).toBeDefined();
});

test("Ctrl+T shows the screens a tab can open, and Ctrl+W closes the tab shown but not the last", async () => {
  await show(stubCore({ ...organizationsOf(orgs, "o1") }));
  expect(tabs()).toEqual([["AAcme · Bots", "true"]]);

  // The last tab stays open.
  fireEvent.keyDown(window, { key: "w", ctrlKey: true });
  expect(tabs()).toEqual([["AAcme · Bots", "true"]]);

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
    ["AAcme · Bots", "false"],
    ["AAcme · Cowork", "true"],
  ]);

  fireEvent.keyDown(window, { key: "w", ctrlKey: true });
  expect(tabs()).toEqual([["AAcme · Bots", "true"]]);
});

test("Ctrl+K lists the commands with the keys of the tabs, and runs one", async () => {
  await show(stubCore({ ...organizationsOf(orgs, "o1") }));

  fireEvent.keyDown(window, { key: "k", ctrlKey: true });
  const palette = await screen.findByRole("dialog", { name: "Commands" });
  const list = within(within(palette).getByRole("list", { name: "Commands" }));
  expect(list.getByRole("button", { name: /New tab/ }).textContent).toContain(
    "Ctrl+T",
  );
  expect(list.getByRole("button", { name: /Close tab/ }).textContent).toContain(
    "Ctrl+W",
  );

  expect(
    list.getByRole("button", { name: /List the commands/ }).textContent,
  ).toContain("Ctrl+K");

  fireEvent.click(list.getByRole("button", { name: "Open Cowork" }));
  expect(screen.queryByRole("dialog", { name: "Commands" })).toBeNull();
  expect(tabs()).toEqual([["AAcme · Cowork", "true"]]);
});

test("keeps the chats collapsed at first, opens them as a list and then a chat", async () => {
  const ada = who("ada", "Ada");
  const send = vi.fn(async () => {});
  await show(
    stubCore({
      ...organizationsOf(orgs, ""),
      participants: async () => [ada],
      send,
    }),
  );

  expect(screen.queryByRole("dialog")).toBeNull();
  click("Chats");
  const dock = await screen.findByRole("dialog", { name: "Chats" });
  fireEvent.click(await within(dock).findByRole("button", { name: /Ada/ }));
  const room = await screen.findByRole("dialog", { name: "Ada" });

  fireEvent.change(within(room).getByLabelText("Message Ada"), {
    target: { value: "hello" },
  });
  fireEvent.click(within(room).getByRole("button", { name: "Send" }));
  await act(async () => {});
  expect(send).toHaveBeenCalledWith("ada", "hello");

  fireEvent.click(within(room).getByRole("button", { name: "Back to chats" }));
  expect(screen.getByRole("dialog", { name: "Chats" })).toBeDefined();
  click("Minimize");
  expect(screen.queryByRole("dialog")).toBeNull();
  expect(screen.getByRole("button", { name: "Chats" })).toBeDefined();
});

test("opens the dock's chat on the Chat screen", async () => {
  const ada = who("ada", "Ada");
  await show(
    stubCore({
      ...organizationsOf(orgs, ""),
      participants: async () => [ada],
    }),
  );
  click("Join or create an organization");
  await screen.findByRole("heading", { level: 2, name: "Join / Create" });

  click("Chats");
  fireEvent.click(await screen.findByRole("button", { name: /Ada/ }));
  click("Open in Chat");

  expect(
    await screen.findByRole("heading", { level: 2, name: "Chat" }),
  ).toBeDefined();
  expect(
    await screen.findByRole("heading", { level: 1, name: "Ada" }),
  ).toBeDefined();
});

test("hides the chats on an organization's Chat screen and shows them elsewhere", async () => {
  await show(
    stubCore({
      ...organizationsOf(orgs, "o1"),
      participants: async () => [who("ada", "Ada")],
    }),
  );
  expect(screen.getByRole("button", { name: "Chats" })).toBeDefined();

  // The organization's menu lists no Chat; the dock opens it.
  click("Chats");
  fireEvent.click(await screen.findByRole("button", { name: /Ada/ }));
  click("Open in Chat");
  await screen.findByRole("heading", { level: 2, name: "Chat" });
  expect(screen.queryByRole("button", { name: "Chats" })).toBeNull();
  expect(screen.queryByRole("dialog")).toBeNull();

  toMenu("Bots");
  expect(screen.getByRole("dialog", { name: "Ada" })).toBeDefined();

  click("You");
  await screen.findByRole("list", { name: "You menu" });
  toMenu("Chat");
  expect(screen.getByRole("dialog", { name: "Ada" })).toBeDefined();
});

test("moves between the tabs by the arrows, Home and End, with only the shown one in the tab order", async () => {
  await show(stubCore({ ...organizationsOf(orgs, "o1") }));
  openInNewTab("Cowork");
  openInNewTab("Products");
  await screen.findByRole("heading", { level: 1, name: "Products" });

  const tab = (name: RegExp) => screen.getByRole("tab", { name });
  expect(tab(/Products/).getAttribute("tabindex")).toBe("0");
  expect(tab(/Bots/).getAttribute("tabindex")).toBe("-1");
  expect(tab(/Products/).getAttribute("aria-controls")).toBe("screen");
  expect(screen.getByRole("tabpanel").getAttribute("aria-labelledby")).toBe(
    tab(/Products/).id,
  );

  fireEvent.keyDown(tab(/Products/), { key: "ArrowRight" });
  await vi.waitFor(() =>
    expect(tab(/Bots/).getAttribute("aria-selected")).toBe("true"),
  );
  expect(document.activeElement).toBe(tab(/Bots/));

  fireEvent.keyDown(tab(/Bots/), { key: "End" });
  await vi.waitFor(() =>
    expect(tab(/Products/).getAttribute("aria-selected")).toBe("true"),
  );
  fireEvent.keyDown(tab(/Products/), { key: "Home" });
  await vi.waitFor(() =>
    expect(tab(/Bots/).getAttribute("aria-selected")).toBe("true"),
  );
  fireEvent.keyDown(tab(/Bots/), { key: "ArrowLeft" });
  await vi.waitFor(() =>
    expect(tab(/Products/).getAttribute("aria-selected")).toBe("true"),
  );

  fireEvent.keyDown(tab(/Products/), { key: "Delete" });
  expect(screen.queryByRole("tab", { name: /Products/ })).toBeNull();
});

test("moves the focus into the dock as it opens, back as it closes, and closes on Escape", async () => {
  await show(stubCore({ ...organizationsOf(orgs, "") }));

  const launcher = screen.getByRole("button", { name: "Chats" });
  expect(launcher.getAttribute("aria-expanded")).toBe("false");
  fireEvent.click(launcher);
  const dock = await screen.findByRole("dialog", { name: "Chats" });
  expect(document.activeElement).toBe(dock);

  fireEvent.keyDown(dock, { key: "Escape" });
  expect(screen.queryByRole("dialog")).toBeNull();
  expect(document.activeElement).toBe(
    screen.getByRole("button", { name: "Chats" }),
  );
});

test("keeps the chat opened in the dock while it is hidden on an organization's Chat", async () => {
  const ada = who("ada", "Ada");
  await show(
    stubCore({
      ...organizationsOf(orgs, "o1"),
      participants: async () => [ada],
    }),
  );
  toMenu("Bots");
  click("Chats");
  fireEvent.click(await screen.findByRole("button", { name: /Ada/ }));
  await screen.findByRole("dialog", { name: "Ada" });

  click("Open in Chat");
  await screen.findByRole("heading", { level: 2, name: "Chat" });
  expect(screen.queryByRole("dialog")).toBeNull();
  toMenu("Bots");

  expect(await screen.findByRole("dialog", { name: "Ada" })).toBeDefined();
});

test("words the rail, the menu, the tabs and the dock in Korean", async () => {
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

  expect(screen.getByRole("navigation", { name: "메인" })).toBeDefined();
  expect(screen.getByRole("button", { name: "스토어" })).toBeDefined();
  expect(screen.getByRole("button", { name: "설정" })).toBeDefined();
  expect(screen.getByRole("tablist", { name: "열린 화면" })).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "Acme 메뉴로 돌아가기" }));
  expect(items("Acme 메뉴")).toEqual(["Cowork", "제품", "봇", "사람"]);
  expect(screen.getByRole("button", { name: "관리" })).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "나" }));
  await screen.findByRole("list", { name: "나 메뉴" });
  expect(items("나 메뉴")).toEqual(["채팅", "받은 편지함", "Cowork", "봇"]);
});

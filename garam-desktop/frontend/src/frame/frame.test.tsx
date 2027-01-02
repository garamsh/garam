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
import type { Core } from "../core/place";
import { stubCore } from "../testing/stubCore";
import { coworkNode } from "../testing/stubCowork";
import { organizationsOf } from "../testing/stubOrganization";

// A build's frame stays the old one; the tests of the new turn it on.
vi.mock("./flag", () => ({ NEW_FRAME: true }));

stubLocalStorage();

afterEach(() => {
  cleanup();
  localStorage.clear();
  vi.restoreAllMocks();
});

const orgs = [{ id: "o1", name: "Acme" }];

async function show(core: Core) {
  render(<App core={core} />);
  await screen.findByRole("button", { name: "Account" });
  await act(async () => {});
}

const menu = () => screen.getByRole("navigation", { name: "Menu" });
const rows = () =>
  within(menu())
    .getAllByRole("button")
    .filter((one) => one.hasAttribute("data-row"))
    .map((one) => one.textContent);
const row = (name: string) =>
  within(menu())
    .getAllByRole("button", { name })
    .find((one) => one.hasAttribute("data-row"))!;
const pickTab = (name: string) =>
  fireEvent.mouseDown(screen.getByRole("tab", { name }), { button: 0 });
// The tab chosen of the head, which is the first row of tabs.
const chosenTab = () =>
  within(screen.getAllByRole("tablist")[0]!).getByRole("tab", {
    selected: true,
  }).textContent;

test("shows four menus, with the search and the settings, in an organization", async () => {
  await show(stubCore({ ...organizationsOf(orgs, "o1") }));

  await waitFor(() =>
    expect(rows()).toEqual(["Inbox", "Chat", "Teams", "Cowork"]),
  );
  expect(screen.getByRole("button", { name: "Search" })).toBeDefined();
  expect(screen.getByRole("button", { name: "Settings" })).toBeDefined();
});

test("keeps the console in Settings, not in the menu", async () => {
  const openLink = vi.fn(async () => {});
  await show(
    stubCore({
      ...organizationsOf(orgs, "o1"),
      web: async () => "https://garam.test",
      openLink,
    }),
  );
  expect(screen.queryByRole("button", { name: "Garam Console" })).toBeNull();

  fireEvent.click(screen.getByRole("button", { name: "Settings" }));
  fireEvent.click(await screen.findByRole("button", { name: "Garam Console" }));

  await waitFor(() =>
    expect(openLink).toHaveBeenCalledWith("https://garam.test/console/orgs/o1"),
  );
});

test("reaches an organization's documents and tasks from Cowork's tabs", async () => {
  await show(stubCore({ ...organizationsOf(orgs, "o1") }));

  fireEvent.click(row("Cowork"));
  expect(chosenTab()).toBe("Recent");
  pickTab("Tasks");

  await waitFor(() => expect(chosenTab()).toBe("Tasks"));
  expect(row("Cowork").getAttribute("aria-current")).toBe("page");
  pickTab("Documents");
  await waitFor(() => expect(chosenTab()).toBe("Documents"));
  expect(row("Cowork").getAttribute("aria-current")).toBe("page");
});

test("keeps people and skills under Teams", async () => {
  await show(stubCore({ ...organizationsOf(orgs, "o1") }));

  fireEvent.click(row("Teams"));

  expect(chosenTab()).toBe("People and bots");
  expect(row("Teams").getAttribute("aria-current")).toBe("page");
});

test("opens a person of no organization on their own bots and documents", async () => {
  await show(stubCore());

  await waitFor(() =>
    expect(rows()).toEqual(["Inbox", "Chat", "Teams", "Cowork"]),
  );
  fireEvent.click(row("Teams"));
  expect(row("Teams").getAttribute("aria-current")).toBe("page");
  fireEvent.click(row("Cowork"));
  expect(chosenTab()).toBe("Documents");
  expect(screen.queryByRole("tab", { name: "Recent" })).toBeNull();
});

test("lists my documents and the organization's beside Cowork, and one trash", async () => {
  await show(stubCore({ ...organizationsOf(orgs, "o1") }));

  fireEvent.click(row("Cowork"));

  expect(
    await screen.findByRole("tree", { name: "My documents" }),
  ).toBeDefined();
  expect(await screen.findByRole("tree", { name: "Acme" })).toBeDefined();
  expect(within(menu()).getAllByRole("button", { name: "Trash" })).toHaveLength(
    1,
  );
});

test("makes a new thing from Cowork's first tab, saying who will see it", async () => {
  await show(stubCore({ ...organizationsOf(orgs, "o1") }));
  fireEvent.click(row("Cowork"));

  fireEvent.keyDown(await screen.findByRole("button", { name: "New" }), {
    key: "Enter",
  });

  // It starts on the person's own documents, which fewer people see.
  const mine = await screen.findByRole("menuitemradio", {
    name: "My documents",
  });
  expect(mine.getAttribute("aria-checked")).toBe("true");
  expect(screen.getByText("Only you see it")).toBeDefined();
  fireEvent.click(screen.getByRole("menuitemradio", { name: "Acme" }));
  expect(screen.getByText("Everyone in Acme sees it")).toBeDefined();
});

test("finds the documents of both spaces with the one search", async () => {
  const base = stubCore({ ...organizationsOf(orgs, "o1") });
  const core = {
    ...base,
    coworkSpace: (id: string) => ({
      ...base.coworkSpace(id),
      tree: async () => [
        coworkNode(id ? "Team plan" : "Reading list", undefined, {
          id: id ? "p-ours" : "p-mine",
        }),
      ],
    }),
  } as typeof base;
  await show(core);

  fireEvent.click(screen.getByRole("button", { name: "Search" }));

  const field = await screen.findByRole("combobox");
  fireEvent.change(field, { target: { value: "plan" } });
  expect(
    await screen.findByRole("option", { name: /Team plan/ }),
  ).toBeDefined();
  fireEvent.change(field, { target: { value: "reading" } });
  expect(
    await screen.findByRole("option", { name: /Reading list/ }),
  ).toBeDefined();
});

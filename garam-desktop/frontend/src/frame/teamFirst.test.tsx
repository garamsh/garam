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

import { App } from "../App";
import type { Bot } from "../core/place";
import { workTaskCalls } from "../core/workTasks";
import { stubCore } from "../testing/stubCore";
import { organizationsOf } from "../testing/stubOrganization";
import { ListingState } from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/app";

// A build's frame stays the old one; the tests of the new turn it on.
vi.mock("./flag", () => ({ NEW_FRAME: true }));

stubLocalStorage();

afterEach(() => {
  cleanup();
  localStorage.clear();
  vi.restoreAllMocks();
});

const nari = {
  name: "nari",
  stopped: false,
  stopping: false,
  activity: {},
} as unknown as Bot;

async function openTeams(assignee = "nari") {
  vi.spyOn(workTaskCalls, "list").mockImplementation((async (
    done: boolean,
  ) => ({
    tasks: done
      ? []
      : [
          {
            org: "",
            title: "Send the quote",
            stage: "doing",
            assignee: { id: assignee, name: "nari", bot: true },
            requestedBy: { id: "you", name: "You", bot: false },
            id: "t1",
            version: 1,
            last: { id: "m1", at: "2027-01-02T00:00:00Z" },
          },
        ],
  })) as never);
  render(
    <App
      core={stubCore({
        tasks: {} as never,
        // nari holds a seat in the organization.
        registrations: async () => [
          {
            bot: "nari",
            organization: "o1",
            slug: "nari-seat",
            state: "active",
          } as never,
        ],
        ...organizationsOf([{ id: "o1", name: "Acme" }], "o1"),
        listBots: async () => ({
          state: ListingState.ListingRead,
          bots: [nari],
          detail: "",
          user: "",
          daemonOlder: false,
        }),
      })}
    />,
  );
  await screen.findByRole("button", { name: "Account" });
  await act(async () => {});
  fireEvent.click(
    within(screen.getByRole("navigation", { name: "Menu" })).getByRole(
      "button",
      { name: "Teams" },
    ),
  );
  return await screen.findByRole("listitem", { name: "My bots" });
}

test("shows the account's own bots under Teams, with what each is on", async () => {
  const own = await openTeams();

  const row = await within(own).findByRole("button", {
    name: /Send the quote/,
  });
  expect(row.textContent).toContain("nari");
});

test("opens all of one's bots from the block's name, with the way back", async () => {
  const own = await openTeams();

  fireEvent.click(within(own).getByRole("button", { name: /^My bots/ }));

  const way = await screen.findByRole("navigation", { name: "breadcrumb" });
  fireEvent.click(within(way).getByRole("button", { name: "Teams" }));
  expect(
    await screen.findByRole("listitem", { name: "My bots" }),
  ).toBeDefined();
});

test("opens a bot's own page with three tabs and its menu at the head", async () => {
  const own = await openTeams();

  fireEvent.click(
    await within(own).findByRole("button", { name: /Send the quote/ }),
  );

  const tabs = await screen.findAllByRole("tab");
  expect(tabs.map((one) => one.textContent)).toEqual([
    "Doing",
    expect.stringMatching(/^Automations/),
    "Settings",
  ]);
  const held = screen.getByRole("region", { name: "Tasks" });
  expect(
    await within(held).findByRole("button", { name: /Send the quote/ }),
  ).toBeDefined();
  expect(within(held).getByRole("button", { name: /assign/i })).toBeDefined();
  fireEvent.click(within(held).getByRole("button", { name: /assign/i }));
  fireEvent.keyDown(await screen.findByRole("dialog"), { key: "Escape" });
  expect(screen.getByRole("region", { name: "Skills" })).toBeDefined();
  expect(screen.getByRole("region", { name: "Inbox" })).toBeDefined();
  const way = screen.getByRole("navigation", { name: "breadcrumb" });
  expect(within(way).getByRole("button", { name: "Teams" })).toBeDefined();
  expect(
    screen.getAllByRole("button", { name: /nari/ }).length,
  ).toBeGreaterThan(0);
});

test("shows an organization's task that names a registered bot by its GRN", async () => {
  const own = await openTeams("grn:o1/iam/bot/nari-seat");

  fireEvent.click(
    await within(own).findByRole("button", { name: /Send the quote/ }),
  );

  const held = await screen.findByRole("region", { name: "Tasks" });
  expect(
    await within(held).findByRole("button", { name: /Send the quote/ }),
  ).toBeDefined();
});

import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { BotOrganizations } from "./BotOrganizations";
import type { Joined, Overview } from "./organization";
import type { Core } from "./place";
import { stubCore } from "./stubCore";

afterEach(cleanup);

const joined = (over: Partial<Joined>): Joined => ({
  id: "o1",
  name: "Acme",
  joinedAt: "2026-12-11T10:00:00Z",
  representative: "ada",
  chosen: false,
  registered: [],
  ...over,
});

const overview = (list: Joined[]): Overview => ({
  current: "",
  joined: list,
  joinable: [],
  signedIn: true,
  owner: "Sam",
});

const show = (core: Core, bot = "bo") =>
  render(<BotOrganizations core={core} bot={bot} />);

test("shows each organization the bot is registered with and whose bot it is", async () => {
  show(
    stubCore({
      organizations: async () =>
        overview([
          joined({ registered: ["bo"] }),
          joined({ id: "o2", name: "Globex" }),
        ]),
    }),
  );

  expect(
    await screen.findByText("Registered with Acme. Owner: Sam."),
  ).toBeDefined();
  expect(screen.queryByText(/Globex/)).toBeNull();
});

test("its owner ends the registration from the bot's screen and the row goes", async () => {
  let held = ["bo"];
  const endRegistration = vi.fn(async () => {
    held = [];
    return joined({});
  });
  show(
    stubCore({
      organizations: async () => overview([joined({ registered: held })]),
      endRegistration,
    }),
  );

  fireEvent.click(
    await screen.findByRole("button", { name: "End registration with Acme" }),
  );

  await vi.waitFor(() =>
    expect(endRegistration).toHaveBeenCalledWith("o1", "bo"),
  );
  expect(
    await screen.findByText("This bot is not registered with an organization."),
  ).toBeDefined();
  expect(
    screen.getByText(/The bot and its memory stay with you/),
  ).toBeDefined();
});

test("the organization's main bot has no registration to end, and a bot in none says so", async () => {
  const { unmount } = show(
    stubCore({ organizations: async () => overview([joined({})]) }),
    "ada",
  );
  expect(
    await screen.findByText("The main bot for Acme. Owner: Sam."),
  ).toBeDefined();
  expect(screen.queryByRole("button", { name: /End registration/ })).toBeNull();
  expect(screen.getByText(/choose another in Settings/)).toBeDefined();
  unmount();

  show(stubCore({ organizations: async () => overview([joined({})]) }));
  expect(
    await screen.findByText("This bot is not registered with an organization."),
  ).toBeDefined();
});

test("tells the owner what the core refused", async () => {
  show(
    stubCore({
      organizations: async () => overview([joined({ registered: ["bo"] })]),
      endRegistration: async () => {
        throw new Error("this PC has not joined that organization");
      },
    }),
  );

  fireEvent.click(
    await screen.findByRole("button", { name: "End registration with Acme" }),
  );

  expect(
    await screen.findByText("this PC has not joined that organization"),
  ).toBeDefined();
});

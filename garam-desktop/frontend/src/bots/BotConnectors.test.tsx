// @vitest-environment jsdom
import {
  cleanup,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, test, vi } from "vitest";

import { BotConnectors } from "./BotConnectors";
import { type Connector, ConnectorState } from "../core/hub";
import { type Core, ListingState } from "../core/place";
import { stubCore } from "../testing/stubCore";

afterEach(cleanup);
Element.prototype.hasPointerCapture = () => false;
Element.prototype.scrollIntoView = () => {};

const connector = (id: string, over: Partial<Connector> = {}): Connector => ({
  id,
  name: id,
  serverUrl: `https://${id}.example/mcp`,
  keyringRef: "",
  provider: "",
  bots: ["ada"],
  ...over,
});

const draw = (
  all: Connector[],
  over: Partial<Core> = {},
  workersOn?: boolean,
) => {
  const core: Core = { ...stubCore(), connectors: async () => all, ...over };
  render(<BotConnectors core={core} bot="ada" workersOn={workersOn} />);
  return core;
};

test("adds a connector and takes one back", async () => {
  const giveConnector = vi.fn(async () => {});
  const takeBackConnector = vi.fn(async () => {});
  draw([connector("files", { bots: [] }), connector("mail")], {
    giveConnector,
    takeBackConnector,
  });
  const user = userEvent.setup();

  const list = await screen.findByRole("list", { name: "Connectors" });
  expect(within(list).queryByText("files")).toBeNull();
  await user.click(screen.getByRole("button", { name: "Add" }));
  await user.click(screen.getByRole("menuitem", { name: "files" }));
  await waitFor(() =>
    expect(giveConnector).toHaveBeenCalledWith("files", "ada"),
  );
  await user.click(screen.getByRole("button", { name: "Take back mail" }));
  await waitFor(() =>
    expect(takeBackConnector).toHaveBeenCalledWith("mail", "ada"),
  );
});

test("says why a bot without isolation is not asked", async () => {
  const listing = await stubCore().daemonStatus();
  draw([connector("files")], {
    daemonStatus: async () => ({
      ...listing,
      state: ListingState.ListingRead,
      status: { ...listing.status, unisolated: ["ada"] },
    }),
  });

  await screen.findByText(/is not isolated/);
});

test("says that a connector needs signing in again", async () => {
  draw([connector("github", { provider: "github" })], {
    connectorTools: async () => ({
      state: ConnectorState.ConnectorSignInAgain,
      tools: [],
      detail: "",
    }),
  });

  await screen.findByText("Sign in again to use it.");
});

test("says why the connectors could not be read or given", async () => {
  draw([connector("files", { bots: [] })], {
    giveConnector: async () => {
      throw new Error("no keyring");
    },
  });
  const user = userEvent.setup();
  await user.click(await screen.findByRole("button", { name: "Add" }));
  await user.click(screen.getByRole("menuitem", { name: "files" }));
  expect((await screen.findByRole("alert")).textContent).toBe(
    "Couldn’t give it: no keyring",
  );

  cleanup();
  draw([], {
    connectors: async () => {
      throw new Error("down");
    },
  });
  expect((await screen.findByRole("alert")).textContent).toBe(
    "Couldn’t read the connectors: down",
  );
});

test("says that an organization blocks a connector, in place of the rest", async () => {
  draw([connector("files", { blocked: ["ada"] })]);

  await screen.findByText(/organization blocks this/);
});

test("a connector says nothing of workers where they are not on", async () => {
  draw([connector("files")]);

  await screen.findByRole("list", { name: "Connectors" });
  expect(screen.queryByRole("switch")).toBeNull();
});

test("keeps a connector from the bot's workers, or gives it to them again", async () => {
  const setConnectorForWorkers = vi.fn(async () => {});
  draw(
    [
      connector("files"),
      connector("mail", { keptFromWorkers: ["ada"] }),
      connector("notes", { keptFromWorkers: ["bo"] }),
    ],
    { setConnectorForWorkers },
    true,
  );
  const user = userEvent.setup();

  const of = (name: string) =>
    screen.getByRole("switch", { name: `Give ${name} to workers too` });
  await screen.findByRole("list", { name: "Connectors" });
  expect(
    ["files", "mail", "notes"].map((n) => of(n).getAttribute("aria-checked")),
  ).toEqual(["true", "false", "true"]);
  await user.click(of("files"));
  expect(setConnectorForWorkers).toHaveBeenLastCalledWith(
    "files",
    "ada",
    false,
  );
  await waitFor(() => expect(of("mail").hasAttribute("disabled")).toBe(false));
  await user.click(of("mail"));
  expect(setConnectorForWorkers).toHaveBeenLastCalledWith("mail", "ada", true);
});

test("says that the switch for workers could not be changed", async () => {
  draw(
    [connector("files")],
    {
      setConnectorForWorkers: async () => {
        throw new Error("no keyring");
      },
    },
    true,
  );
  await userEvent.setup().click(await screen.findByRole("switch"));

  expect((await screen.findByRole("alert")).textContent).toBe(
    "Couldn’t change it: no keyring",
  );
});

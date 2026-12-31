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

const draw = (all: Connector[], over: Partial<Core> = {}) => {
  const core: Core = { ...stubCore(), connectors: async () => all, ...over };
  render(<BotConnectors core={core} bot="ada" />);
  return core;
};

const value = (name: string) =>
  screen.findByRole("combobox", { name: `${name}: allow or ask` });

test("shows each given connector's value and keeps the one picked", async () => {
  const setConnectorAsks = vi.fn(async () => {});
  draw([connector("files")], { setConnectorAsks });
  const user = userEvent.setup();

  const chosen = await value("files");
  expect(chosen.textContent).toBe("Always allow");
  expect(screen.queryByText(/begun in your chat/)).toBeNull();

  await user.click(chosen);
  await user.click(screen.getByRole("option", { name: /Always ask/ }));

  await waitFor(() =>
    expect(setConnectorAsks).toHaveBeenCalledWith("files", "ada", true),
  );
});

test("says where a bot that asks does, and that all of a server added by hand is asked", async () => {
  draw([
    connector("files", { asking: ["ada"] }),
    connector("github", { asking: ["ada"], provider: "github" }),
  ]);

  expect((await value("files")).textContent).toBe("Always ask");
  screen.getByText(/begun in your chat/);
  expect(screen.getAllByText(/added this server yourself/)).toHaveLength(1);
});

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

test("has no value to choose for a bot without isolation", async () => {
  const listing = await stubCore().daemonStatus();
  draw([connector("files", { asking: ["ada"] })], {
    daemonStatus: async () => ({
      ...listing,
      state: ListingState.ListingRead,
      status: { ...listing.status, unisolated: ["ada"] },
    }),
  });

  await screen.findByText(/is not isolated/);
  expect(screen.queryByRole("combobox")).toBeNull();
  expect(screen.queryByText(/begun in your chat/)).toBeNull();
});

test("says in the value's place that a connector needs signing in again", async () => {
  draw([connector("github", { provider: "github" })], {
    connectorTools: async () => ({
      state: ConnectorState.ConnectorSignInAgain,
      tools: [],
      detail: "",
    }),
  });

  await screen.findByText("Sign in again to use it.");
  expect(screen.queryByRole("combobox")).toBeNull();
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
  expect(screen.queryByRole("combobox")).toBeNull();
});

test("keeps a changed value locked until it is read again", async () => {
  let answer: (all: Connector[]) => void = () => {};
  let fail: (error: Error) => void = () => {};
  let reads = 0;
  draw([], {
    connectors: () =>
      ++reads === 1
        ? Promise.resolve([connector("files")])
        : new Promise((resolve, reject) => {
            answer = resolve;
            fail = reject;
          }),
    setConnectorAsks: async () => {},
  });
  const user = userEvent.setup();
  const value = () => screen.getByRole("combobox");

  const choose = async (name: RegExp) => {
    await user.click(value());
    await user.click(screen.getByRole("option", { name }));
  };
  await screen.findByRole("combobox");
  await choose(/Always ask/);
  await waitFor(() => expect(reads).toBe(2));
  expect(value().hasAttribute("disabled")).toBe(true);
  answer([connector("files", { asking: ["ada"] })]);
  await waitFor(() => expect(value().hasAttribute("disabled")).toBe(false));

  await choose(/Always allow/);
  await waitFor(() => expect(reads).toBeGreaterThan(2));
  fail(new Error("down"));
  await screen.findByRole("alert");
  expect(screen.queryByRole("combobox")).toBeNull();
});

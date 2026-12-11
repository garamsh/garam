import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { Connectors } from "./Connectors";
import type {
  Connector,
  ConnectorAnswer,
  HubCore,
  NewConnector,
  Participant,
} from "./hub";
import { Inbox } from "./Inbox";
import { stubHub } from "./stubHub";

afterEach(cleanup);

const who = (id: string, kind: Participant["kind"], name: string) => ({
  id,
  kind,
  name,
  role: "",
  soul: "",
});

const files: Connector = {
  id: "files",
  name: "Files",
  serverUrl: "https://files.example/mcp",
  bots: [],
};

// A hub keeping connectors as the core does: a bot given one is listed
// with it, and granting a bot's request for one gives it.
const hubWith = (kept: Connector[], over: Partial<HubCore> = {}) => {
  let all = kept;
  const set = (id: string, bots: (now: string[]) => string[]) => {
    all = all.map((one) =>
      one.id === id ? { ...one, bots: bots(one.bots) } : one,
    );
  };
  const added: NewConnector[] = [];
  const core: HubCore = {
    ...stubHub,
    participants: async () => [
      who("owner", "person", "Sam"),
      who("ada", "bot", "Ada"),
      who("bo", "bot", "Bo"),
    ],
    connectors: async () => all,
    connectorTools: async () => ({
      state: "done",
      tools: [
        { name: "search", description: "Finds files" },
        { name: "read", description: "Reads a file" },
      ],
      detail: "",
    }),
    addConnector: async (connector) => {
      added.push(connector);
      const one = {
        id: connector.name.toLowerCase(),
        name: connector.name,
        serverUrl: connector.serverUrl,
        bots: [],
      };
      all = [...all, one];
      return { state: "done", connector: one, detail: "" };
    },
    giveConnector: async (id, bot) => set(id, (now) => [...now, bot]),
    takeBackConnector: async (id, bot) =>
      set(id, (now) => now.filter((one) => one !== bot)),
    removeConnector: async (id) => {
      all = all.filter((one) => one.id !== id);
      return { state: "done", detail: "" };
    },
    grantRequests: async () => [
      { id: "r1", principal: "bo", action: "tool.call", resource: "files" },
    ],
    approveGrantRequest: async () => set("files", (now) => [...now, "bo"]),
    ...over,
  };
  return { core, added };
};

const card = (name: string) => screen.findByRole("article", { name });

test("lists each connector with its server, its tools and its bots", async () => {
  render(<Connectors core={hubWith([{ ...files, bots: ["ada"] }]).core} />);
  const files_ = await card("Files");

  expect(files_.textContent).toContain("https://files.example/mcp");
  const tools = await within(files_).findByRole("region", { name: "Tools" });
  expect(tools.textContent).toContain("Its server answers with 2 tools.");
  expect(within(tools).getByText("search").title).toBe("Finds files");
  expect(within(tools).getByText("read")).toBeDefined();
  const bots = within(files_).getByRole("region", { name: "Bots given it" });
  expect(within(bots).getByRole("listitem").textContent).toContain("Ada");
});

test("adds a server by hand under the advanced option and clears its token", async () => {
  const { core, added } = hubWith([]);
  render(<Connectors core={core} />);
  expect(await screen.findByText("No connectors yet.")).toBeDefined();
  expect(screen.queryByRole("form", { name: "Add an MCP server" })).toBeNull();

  fireEvent.click(
    screen.getByRole("button", { name: "Advanced: add an MCP server by hand" }),
  );
  const form = screen.getByRole("form", { name: "Add an MCP server" });
  const token = within(form).getByLabelText<HTMLInputElement>(
    "Token (optional)",
    { exact: false },
  );
  expect(token.type).toBe("password");
  fireEvent.change(within(form).getByLabelText("Name"), {
    target: { value: "Files" },
  });
  fireEvent.change(within(form).getByLabelText("Server URL"), {
    target: { value: "https://files.example/mcp" },
  });
  fireEvent.change(token, { target: { value: "s3cret" } });
  fireEvent.click(within(form).getByRole("button", { name: "Add connector" }));

  expect(await card("Files")).toBeDefined();
  expect(added).toEqual([
    { name: "Files", serverUrl: "https://files.example/mcp", token: "s3cret" },
  ]);
  expect(token.value).toBe("");
  const advanced = screen.getByRole("region", { name: "Advanced" });
  expect(within(advanced).getByRole("status").textContent).toBe("Added Files.");
  expect(document.body.textContent).not.toContain("s3cret");
});

test("says a missing keyring in words the owner acts on and keeps the form", async () => {
  const { core } = hubWith([], {
    addConnector: async () => ({
      state: "noKeyring",
      detail: "no Secret Service keyring answers on this computer",
    }),
  });
  render(<Connectors core={core} />);
  fireEvent.click(
    await screen.findByRole("button", {
      name: "Advanced: add an MCP server by hand",
    }),
  );
  const form = screen.getByRole("form", { name: "Add an MCP server" });
  fireEvent.change(within(form).getByLabelText("Name"), {
    target: { value: "Files" },
  });
  fireEvent.change(within(form).getByLabelText("Server URL"), {
    target: { value: "https://files.example/mcp" },
  });
  fireEvent.click(within(form).getByRole("button", { name: "Add connector" }));

  expect((await within(form).findByRole("alert")).textContent).toBe(
    "This computer has no keyring to keep a connector’s token in. Install and start a Secret Service keyring, such as GNOME Keyring, then try again.",
  );
  expect(within(form).getByLabelText<HTMLInputElement>("Name").value).toBe(
    "Files",
  );
});

test("says a refused token in words the owner acts on and asks again", async () => {
  const connectorTools = vi
    .fn<(id: string) => Promise<ConnectorAnswer>>()
    .mockResolvedValueOnce({ state: "signInAgain", detail: "refused" })
    .mockResolvedValue({
      state: "noAnswer",
      detail: "the connector's server did not answer as an MCP server",
    });
  render(<Connectors core={hubWith([files], { connectorTools }).core} />);
  const files_ = await card("Files");

  expect((await within(files_).findByRole("alert")).textContent).toBe(
    "Its server refused the token, or the keyring no longer holds it. Remove the connector and add it again with a token the server accepts.",
  );
  fireEvent.click(within(files_).getByRole("button", { name: "Check again" }));

  await waitFor(() =>
    expect(within(files_).getByRole("alert").textContent).toBe(
      "Its server doesn’t answer: the connector's server did not answer as an MCP server",
    ),
  );
  expect(connectorTools).toHaveBeenCalledTimes(2);
});

test("gives a bot a connector and takes it back", async () => {
  const giveConnector = vi.fn<HubCore["giveConnector"]>();
  const takeBackConnector = vi.fn<HubCore["takeBackConnector"]>();
  const { core } = hubWith([files]);
  giveConnector.mockImplementation(core.giveConnector);
  takeBackConnector.mockImplementation(core.takeBackConnector);
  render(<Connectors core={{ ...core, giveConnector, takeBackConnector }} />);
  const files_ = await card("Files");
  expect(within(files_).getByText("No bot has it yet.")).toBeDefined();

  const choose = within(files_).getByRole<HTMLSelectElement>("combobox");
  await waitFor(() => expect(choose.options).toHaveLength(3));
  fireEvent.change(choose, { target: { value: "ada" } });
  fireEvent.click(within(files_).getByRole("button", { name: "Give" }));

  const takeBack = await within(files_).findByRole("button", {
    name: "Take back from Ada",
  });
  expect(giveConnector).toHaveBeenCalledWith("files", "ada");
  fireEvent.click(takeBack);

  expect(await within(files_).findByText("No bot has it yet.")).toBeDefined();
  expect(takeBackConnector).toHaveBeenCalledWith("files", "ada");
});

test("removes a connector once the owner confirms", async () => {
  const removeConnector = vi.fn<HubCore["removeConnector"]>();
  const { core } = hubWith([files]);
  removeConnector.mockImplementation(core.removeConnector);
  render(<Connectors core={{ ...core, removeConnector }} />);
  const files_ = await card("Files");

  fireEvent.click(within(files_).getByRole("button", { name: "Remove" }));
  const ask = within(files_).getByRole("group", { name: "Remove Files?" });
  fireEvent.click(within(ask).getByRole("button", { name: "Keep it" }));
  expect(removeConnector).not.toHaveBeenCalled();

  fireEvent.click(within(files_).getByRole("button", { name: "Remove" }));
  fireEvent.click(within(files_).getByRole("button", { name: "Remove Files" }));

  expect(await screen.findByText("No connectors yet.")).toBeDefined();
  expect(removeConnector).toHaveBeenCalledWith("files");
});

test("says a removal the keyring stopped in words the owner acts on", async () => {
  const { core } = hubWith([files], {
    removeConnector: async () => ({
      state: "keyringLocked",
      detail: "the Secret Service keyring is locked",
    }),
  });
  render(<Connectors core={core} />);
  const files_ = await card("Files");

  fireEvent.click(within(files_).getByRole("button", { name: "Remove" }));
  fireEvent.click(within(files_).getByRole("button", { name: "Remove Files" }));

  expect(
    await within(files_).findByText(
      "The keyring is locked. Unlock it when your computer asks, then try again.",
    ),
  ).toBeDefined();
  expect(await card("Files")).toBeDefined();
});

test("a grant in the inbox names the connector and shows on the connectors screen", async () => {
  const { core } = hubWith([files]);
  render(<Inbox core={core} />);
  const request = await screen.findByRole("article", {
    name: "Grant request from Bo",
  });
  await waitFor(() =>
    expect(request.textContent).toContain("Bo asks to use the connector Files"),
  );
  const grant = within(request).getByRole<HTMLButtonElement>("button", {
    name: "Grant",
  });
  await waitFor(() => expect(grant.disabled).toBe(false));
  fireEvent.click(grant);
  await waitFor(() => expect(grant.disabled).toBe(false));
  cleanup();

  render(<Connectors core={core} />);
  const files_ = await card("Files");
  await waitFor(() =>
    expect(
      within(files_).getByRole("button", { name: "Take back from Bo" }),
    ).toBeDefined(),
  );
});

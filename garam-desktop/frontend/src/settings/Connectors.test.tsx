import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { RequestState } from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/message";
import { Action } from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/permission";
import { Connectors, type ConnectorsCore } from "./Connectors";
import {
  type Connector,
  type ConnectorAnswer,
  ConnectorState,
  type HubCore,
  Kind,
  type NewConnector,
  type Participant,
  type SignIn,
  type SignInProgress,
  SignInState,
} from "../core/hub";
import { Inbox } from "../inbox/Inbox";
import { stubHub } from "../testing/stubHub";
import { stubOrganization } from "../testing/stubOrganization";
import { stubRegisteredBots } from "../testing/stubRegisteredBots";

// jsdom implements neither, and the choice calls both while opening.
Element.prototype.hasPointerCapture = () => false;
Element.prototype.scrollIntoView = () => {};

afterEach(cleanup);

const who = (id: string, kind: Participant["kind"], name: string) => ({
  id,
  kind,
  name,
  role: "",
  look: "",
});

const files: Connector = {
  id: "files",
  name: "Files",
  serverUrl: "https://files.example/mcp",
  keyringRef: "",
  provider: "",
  bots: [],
};

// A hub keeping connectors as the core does: a bot given one is listed
// with it, and granting a bot's request for one gives it.
const hubWith = (kept: Connector[], over: Partial<ConnectorsCore> = {}) => {
  let all = kept;
  const set = (id: string, bots: (now: string[]) => string[]) => {
    all = all.map((one) =>
      one.id === id ? { ...one, bots: bots(one.bots ?? []) } : one,
    );
  };
  const added: NewConnector[] = [];
  const core: ConnectorsCore = {
    ...stubHub,
    ...stubOrganization,
    ...stubRegisteredBots,
    openLink: () => {},
    copy: async () => {},
    participants: async () => [
      who("owner", Kind.KindPerson, "Sam"),
      who("ada", Kind.KindBot, "Ada"),
      who("bo", Kind.KindBot, "Bo"),
    ],
    connectors: async () => all,
    connectorTools: async () => ({
      state: ConnectorState.ConnectorDone,
      tools: [
        { name: "search", description: "Finds files", schema: null },
        { name: "read", description: "Reads a file", schema: null },
      ],
      detail: "",
    }),
    addConnector: async (connector) => {
      added.push(connector);
      const one = {
        id: connector.name.toLowerCase(),
        name: connector.name,
        serverUrl: connector.serverUrl,
        keyringRef: "",
        provider: "",
        bots: [],
      };
      all = [...all, one];
      return {
        state: ConnectorState.ConnectorDone,
        connector: one,
        detail: "",
      };
    },
    giveConnector: async (id, bot) => set(id, (now) => [...now, bot]),
    takeBackConnector: async (id, bot) =>
      set(id, (now) => now.filter((one) => one !== bot)),
    removeConnector: async (id) => {
      all = all.filter((one) => one.id !== id);
      return { state: ConnectorState.ConnectorDone, detail: "" };
    },
    grantRequests: async () => [
      {
        id: "r1",
        principal: "bo",
        action: Action.ActionToolCall,
        resource: "files",
        state: RequestState.RequestOpen,
        askedAt: "2026-12-11T10:00:00Z",
      },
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
  expect(await screen.findByRole("article", { name: "Notion" })).toBeDefined();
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
      state: ConnectorState.ConnectorNoKeyring,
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
    .mockResolvedValueOnce({
      state: ConnectorState.ConnectorSignInAgain,
      detail: "refused",
    })
    .mockResolvedValue({
      state: ConnectorState.ConnectorNoAnswer,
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

  fireEvent.keyDown(
    await within(files_).findByRole("combobox", { name: "Give it to" }),
    { key: "Enter" },
  );
  fireEvent.keyDown(await screen.findByRole("option", { name: "Ada" }), {
    key: "Enter",
  });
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

  expect(await screen.findByRole("article", { name: "Notion" })).toBeDefined();
  expect(removeConnector).toHaveBeenCalledWith("files");
});

test("says a removal the keyring stopped in words the owner acts on", async () => {
  const { core } = hubWith([files], {
    removeConnector: async () => ({
      state: ConnectorState.ConnectorKeyringLocked,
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
  fireEvent.click(await screen.findByRole("tab", { name: /Notifications/ }));
  fireEvent.click(
    await screen.findByRole("button", {
      name: /Bo asks to use the connector Files/,
    }),
  );
  const request = screen.getByRole("region", { name: "Opened" });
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

const signIn: SignIn = {
  id: "s1",
  provider: "github",
  userCode: "WDJB-MJHT",
  verificationUri: "https://github.com/login/device",
  expiresAt: "2026-12-11T10:15:00Z",
};

const github: Connector = {
  id: "github",
  name: "GitHub",
  serverUrl: "https://api.githubcopilot.com/mcp/",
  keyringRef: "",
  provider: "github",
  bots: [],
};

// A hub where signing in to GitHub starts signIn and comes to progress.
const signingIn = (
  kept: Connector[],
  progress: () => Promise<SignInProgress>,
  over: Partial<ConnectorsCore> = {},
) => {
  const openLink = vi.fn();
  const startConnectorSignIn = vi.fn(async () => ({
    state: ConnectorState.ConnectorDone,
    signIn,
    detail: "",
  }));
  const { core } = hubWith(kept, {
    openLink,
    startConnectorSignIn,
    connectorSignInProgress: progress,
    ...over,
  });
  return { core, openLink, startConnectorSignIn };
};

test("connects GitHub with one button: the browser opens and the code waits", async () => {
  const copy = vi.fn(async () => {});
  const { core, openLink, startConnectorSignIn } = signingIn(
    [],
    async () => ({ state: SignInState.SignInWaiting, detail: "" }),
    { copy },
  );
  render(<Connectors core={core} />);

  fireEvent.click(
    await screen.findByRole("button", { name: "Connect GitHub" }),
  );

  const waiting = await screen.findByRole("region", {
    name: "Signing in to GitHub",
  });
  expect(startConnectorSignIn).toHaveBeenCalledWith("github");
  expect(openLink).toHaveBeenCalledWith("https://github.com/login/device");
  expect(within(waiting).getByText("WDJB-MJHT")).toBeDefined();
  fireEvent.click(within(waiting).getByRole("button", { name: "Copy code" }));
  expect(copy).toHaveBeenCalledWith("WDJB-MJHT");
  fireEvent.click(
    within(waiting).getByRole("button", { name: "Open GitHub again" }),
  );
  expect(openLink).toHaveBeenCalledTimes(2);
});

test("shows the GitHub connector once the sign-in is done", async () => {
  let kept: Connector[] = [];
  const { core } = signingIn([], async () => {
    kept = [github];
    return { state: SignInState.SignInDone, connector: github, detail: "" };
  });
  render(<Connectors core={{ ...core, connectors: async () => kept }} />);

  fireEvent.click(
    await screen.findByRole("button", { name: "Connect GitHub" }),
  );

  expect(
    (await screen.findByText("Connected GitHub.")).getAttribute("role"),
  ).toBe("status");
  const card_ = await card("GitHub");
  expect(
    (await within(card_).findByRole("region", { name: "Tools" })).textContent,
  ).toContain("Its server answers with 2 tools.");
  expect(screen.queryByRole("button", { name: "Connect GitHub" })).toBeNull();
});

test("says a service connected only once its connector is read, and offers it no second time", async () => {
  let done = false;
  let read = () => {};
  const listed = new Promise<Connector[]>((resolve) => {
    read = () => resolve([github]);
  });
  const connectors = vi.fn(async () => (done ? listed : []));
  const { core } = signingIn([], async () => {
    done = true;
    return { state: SignInState.SignInDone, connector: github, detail: "" };
  });
  render(<Connectors core={{ ...core, connectors }} />);

  fireEvent.click(
    await screen.findByRole("button", { name: "Connect GitHub" }),
  );
  // The sign-in is done and the list is still on its way.
  await waitFor(() => expect(connectors).toHaveBeenCalledTimes(2));

  expect(screen.queryByRole("button", { name: "Connect GitHub" })).toBeNull();
  expect(screen.queryByText("Connected GitHub.")).toBeNull();

  read();

  expect(await screen.findByText("Connected GitHub.")).toBeDefined();
  expect(
    within(await card("GitHub")).getByRole("button", { name: "Remove" }),
  ).toBeDefined();
});

test("says how a sign-in ended and offers it again", async () => {
  for (const [state, words] of [
    [SignInState.SignInRefused, "You refused the sign-in at GitHub."],
    [
      SignInState.SignInExpired,
      "The code expired before it was entered. Try again.",
    ],
    [SignInState.SignInFailed, "Couldn’t connect to GitHub."],
    [SignInState.SignInRejected, "GitHub refused the request."],
  ] as const) {
    const { core } = signingIn([], async () => ({
      state,
    }));
    render(<Connectors core={core} />);

    fireEvent.click(
      await screen.findByRole("button", { name: "Connect GitHub" }),
    );

    expect(await screen.findByText(words)).toBeDefined();
    expect(
      screen.getByRole("button", { name: "Connect GitHub" }),
    ).toBeDefined();
    expect(
      screen.queryByRole("region", { name: "Signing in to GitHub" }),
    ).toBeNull();
    cleanup();
  }
});

test("cancels a sign-in the owner no longer wants", async () => {
  const cancelConnectorSignIn = vi.fn(async () => {});
  const { core } = signingIn(
    [],
    async () => ({ state: SignInState.SignInWaiting, detail: "" }),
    { cancelConnectorSignIn },
  );
  render(<Connectors core={core} />);
  fireEvent.click(
    await screen.findByRole("button", { name: "Connect GitHub" }),
  );
  const waiting = await screen.findByRole("region", {
    name: "Signing in to GitHub",
  });

  fireEvent.click(within(waiting).getByRole("button", { name: "Cancel" }));

  expect(
    await screen.findByRole("button", { name: "Connect GitHub" }),
  ).toBeDefined();
  expect(cancelConnectorSignIn).toHaveBeenCalledWith("s1");
});

test("says a missing keyring before a sign-in starts", async () => {
  const { core, openLink } = signingIn(
    [],
    async () => ({ state: SignInState.SignInWaiting, detail: "" }),
    {
      startConnectorSignIn: async () => ({
        state: ConnectorState.ConnectorNoKeyring,
        detail: "no Secret Service keyring answers",
      }),
    },
  );
  render(<Connectors core={core} />);

  fireEvent.click(
    await screen.findByRole("button", { name: "Connect GitHub" }),
  );

  expect((await screen.findByRole("alert")).textContent).toBe(
    "This computer has no keyring to keep a connector’s token in. Install and start a Secret Service keyring, such as GNOME Keyring, then try again.",
  );
  expect(openLink).not.toHaveBeenCalled();
});

test("signs GitHub in again where its token was refused, keeping its bots", async () => {
  let refused = true;
  const { core, startConnectorSignIn } = signingIn(
    [{ ...github, bots: ["ada"] }],
    async () => {
      refused = false;
      return { state: SignInState.SignInDone, connector: github, detail: "" };
    },
    {
      connectorTools: async () =>
        refused
          ? { state: ConnectorState.ConnectorSignInAgain, detail: "refused" }
          : { state: ConnectorState.ConnectorDone, tools: [], detail: "" },
    },
  );
  render(<Connectors core={core} />);
  const card_ = await card("GitHub");

  expect((await within(card_).findByRole("alert")).textContent).toBe(
    "GitHub refused its token, or the keyring no longer holds it. Sign in again: the bots given it keep it.",
  );
  fireEvent.click(
    within(card_).getByRole("button", { name: "Sign in to GitHub again" }),
  );

  expect(startConnectorSignIn).toHaveBeenCalledWith("github");
  // Signed in again, its tools are read again.
  expect(
    (await within(card_).findByRole("region", { name: "Tools" })).textContent,
  ).toContain("Its server answers with 0 tools.");
  expect(within(card_).queryByRole("alert")).toBeNull();
  expect(
    within(card_).getByRole("button", { name: "Take back from Ada" }),
  ).toBeDefined();
});

const notion: Connector = {
  id: "notion",
  name: "Notion",
  serverUrl: "https://mcp.notion.com/mcp",
  keyringRef: "connector/notion",
  provider: "notion",
  bots: [],
};

// A sign-in by a code, which has no code for the owner to enter.
const byCode: SignIn = {
  id: "s2",
  provider: "notion",
  userCode: "",
  verificationUri: "https://mcp.notion.com/authorize?state=x",
  expiresAt: "2026-12-11T10:15:00Z",
};

const connectNotion = async (
  progress: () => Promise<SignInProgress>,
  over: Partial<ConnectorsCore> = {},
) => {
  const signing = signingIn([], progress, {
    startConnectorSignIn: vi.fn(async () => ({
      state: ConnectorState.ConnectorDone,
      signIn: byCode,
      detail: "",
    })),
    ...over,
  });
  render(<Connectors core={signing.core} />);
  fireEvent.click(
    await screen.findByRole("button", { name: "Connect Notion" }),
  );
  return { ...signing, dialog: await screen.findByRole("dialog") };
};

test("a sign-in with no code waits in a dialog that can be cancelled", async () => {
  const cancelConnectorSignIn = vi.fn(async () => {});
  const { dialog, openLink } = await connectNotion(
    async () => ({ state: SignInState.SignInWaiting, detail: "" }),
    { cancelConnectorSignIn },
  );

  expect(dialog.textContent).toContain("Connect Notion");
  expect(dialog.textContent).toContain(
    "Sign in to Notion in your browser and allow it.",
  );
  expect(within(dialog).getByRole("status").textContent).toBe("Waiting");
  expect(openLink).toHaveBeenCalledWith(byCode.verificationUri);
  fireEvent.click(
    within(dialog).getByRole("button", { name: "Open Notion again" }),
  );
  expect(openLink).toHaveBeenCalledTimes(2);
  fireEvent.click(within(dialog).getByRole("button", { name: "Cancel" }));

  expect(cancelConnectorSignIn).toHaveBeenCalledWith("s2");
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
});

test("a sign-in with no code says in its dialog why it did not connect", async () => {
  for (const [state, words] of [
    [SignInState.SignInRefused, "Not connected: Notion didn’t allow it."],
    [
      SignInState.SignInExpired,
      "Not connected: it wasn’t allowed within 10 minutes.",
    ],
  ] as const) {
    await connectNotion(async () => ({ state, detail: "" }));

    const why = await screen.findByText(words);
    expect(why.getAttribute("role")).toBe("alert");
    fireEvent.click(screen.getByRole("button", { name: "Try again" }));
    await screen.findByText(words);
    fireEvent.click(screen.getByRole("button", { name: "Close" }));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    cleanup();
  }
});

test("a connected service says what it does and that it is connected", async () => {
  render(<Connectors core={hubWith([notion]).core} />);
  const connected = await card("Notion");

  expect(connected.textContent).toContain("Reads and writes pages");
  expect(await within(connected).findByText("Connected")).toBeDefined();
  expect(connected.textContent).not.toContain(notion.serverUrl);
  expect(screen.queryByRole("button", { name: "Connect Notion" })).toBeNull();
});

test("a service whose server refuses the sign-in is not said connected", async () => {
  const { core } = hubWith([notion], {
    connectorTools: async () => ({
      state: ConnectorState.ConnectorSignInAgain,
      detail: "",
    }),
  });
  render(<Connectors core={core} />);
  const refused = await card("Notion");

  await within(refused).findByRole("button", {
    name: "Sign in to Notion again",
  });
  expect(within(refused).queryByText("Connected")).toBeNull();
});

test("says so where the browser did not open", async () => {
  await connectNotion(async () => ({ state: SignInState.SignInWaiting }), {
    openLink: () => Promise.reject(new Error("no browser")),
  });

  expect(
    (
      await screen.findByText("The browser didn’t open. Try opening it again.")
    ).getAttribute("role"),
  ).toBe("alert");
});

test("a sign-in that could not start is said without the core's words", async () => {
  const { core } = signingIn([], async () => ({ state: SignInState.$zero }), {
    startConnectorSignIn: async () => {
      throw new Error("Post https://mcp.notion.com/register: refused");
    },
  });
  render(<Connectors core={core} />);
  fireEvent.click(
    await screen.findByRole("button", { name: "Connect Notion" }),
  );

  const said = await screen.findByRole("alert");
  expect(said.textContent).toBe("Couldn’t connect to Notion.");
});

test("a connected service is not said connected before its tools are read", async () => {
  const { core } = hubWith([notion], {
    connectorTools: () => new Promise(() => {}),
  });
  render(<Connectors core={core} />);
  const waiting = await card("Notion");

  expect(within(waiting).queryByText("Connected")).toBeNull();
});

test("removing a service says where else its access is withdrawn", async () => {
  render(<Connectors core={hubWith([notion, files]).core} />);
  const line = "You can also withdraw its access in Notion’s settings.";

  fireEvent.click(
    within(await card("Notion")).getByRole("button", { name: "Remove" }),
  );
  expect(screen.getByText(line)).toBeDefined();
  fireEvent.click(
    within(await card("Files")).getByRole("button", { name: "Remove" }),
  );
  expect(screen.queryByText(/access in Files/)).toBeNull();
});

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

import { BOT_CHARACTERS } from "@garam/design/lib/bot-look";
import { stubLocalStorage } from "@garam/design/testing/storage";

import { Origin } from "../../bindings/github.com/garamsh/garam/bot/api/daemon/v1alpha1";
import { App } from "../App";
import { type HubCore, Kind, type NewBot, type Participant } from "../core/hub";
import {
  AccountsState,
  type Bot,
  type Core,
  Fault,
  ListingState,
  LoginState,
  StartOutcome,
} from "../core/place";
import { toMenu } from "../testing/shellTesting";
import { chooseRole } from "../testing/chooseRole";
import { stubCore } from "../testing/stubCore";
import { catalog } from "../testing/stubSettings";

stubLocalStorage();

afterEach(() => {
  cleanup();
  localStorage.clear();
  vi.restoreAllMocks();
});

// jsdom lays nothing out; the model list asks for both.
globalThis.ResizeObserver = class {
  observe() {}
  unobserve() {}
  disconnect() {}
};
Element.prototype.scrollIntoView = () => {};

const owner: Participant = {
  id: "owner",
  kind: Kind.KindPerson,
  name: "Sam",
  role: "",
  look: "",
};
const loa: Participant = {
  id: "loa",
  kind: Kind.KindBot,
  name: "Loa",
  role: "Plans my week",
  look: JSON.stringify({
    color: "teal",
    head: "cap",
    face: null,
    tool: null,
  }),
};

// A PC with no bot, whose hub keeps the bots made on it.
function pc(over: Partial<Core> = {}) {
  const hub = [owner];
  const createBot = vi.fn<HubCore["createBot"]>(async (bot: NewBot) => {
    const made = { ...loa, name: bot.name, look: bot.look };
    hub.push(made);
    return made;
  });
  return {
    createBot,
    core: stubCore({
      participants: async () => [...hub],
      createBot,
      ...over,
    }),
  };
}

const fill = (label: string, value: string) =>
  fireEvent.change(screen.getByLabelText(label), { target: { value } });
const click = (name: string | RegExp) =>
  fireEvent.click(screen.getByRole("button", { name }));
const heading = (name: string) =>
  screen.findByRole("heading", { level: 1, name });
// The full card a PC's later bots are made with, from Bots: the first
// screen asks for a name alone (ADR-0364, S10·1).
async function card() {
  await heading("Name your first bot");
  // The first screen is Bots' own, so the list is reached from another.
  toMenu("Inbox");
  toMenu("My bots");
  fireEvent.click(await screen.findByRole("button", { name: "New bot" }));
  await heading("New bot");
}
// The card with a role chosen, which shows its fields.
async function roleCard() {
  await card();
  chooseRole();
}
const layers = (within_: Element) =>
  [...within_.querySelectorAll("img")].map((img) =>
    img.getAttribute("data-layer"),
  );

const loggedIn: Core["login"] = async () => ({
  state: LoginState.LoginRead,
  detail: "",
  login: {
    harness: "claude-code",
    state: "loggedIn",
    account: "sam@example.com",
  },
});

test("opens on naming the first bot where the PC has no bot", async () => {
  render(<App core={pc().core} />);

  await heading("Name your first bot");

  // One field: what the bot is for and the rest are asked later.
  expect(screen.getByLabelText("Name")).toBeDefined();
  expect(screen.queryByLabelText("What is it for?")).toBeNull();
  expect(screen.queryByRole("button", { name: "Cancel" })).toBeNull();
});

test("opens on the chats where a bot exists", async () => {
  render(<App core={stubCore({ participants: async () => [loa, owner] })} />);

  await heading("Loa");
});

test("opens on the chats where the daemon holds a bot the hub does not", async () => {
  const bot: Bot = {
    name: "reviewer",
    origin: Origin.OriginFile,
    owner: "",
    revision: "",
    role: "",
    harness: "claude-code",
    model: "",
    stopped: false,
    stopping: false,
    activity: { finished: [] },
    available: {
      status: "True",
      reason: "Available",
      since: "2026-12-11T10:00:00Z",
    },
    fault: Fault.NoFault,
  };
  render(
    <App
      core={stubCore({
        listBots: async () => ({
          state: ListingState.ListingRead,
          bots: [bot],
          detail: "",
          user: "",
          daemonOlder: false,
        }),
      })}
    />,
  );

  expect(await screen.findByRole("button", { name: "New bot" })).toBeDefined();
});

test("makes the first bot from its name alone, with a look drawn at random, and opens its chat", async () => {
  vi.spyOn(Math, "random").mockReturnValue(0.99);
  const { core, createBot } = pc({ login: loggedIn });
  render(<App core={core} />);
  await heading("Name your first bot");
  expect(screen.queryByRole("radio", { name: "Researcher" })).toBeNull();

  fill("Name", "Loa");
  fireEvent.submit(screen.getByLabelText("Name"));

  expect(await screen.findByLabelText("Message to Loa")).toBeDefined();
  expect(createBot).toHaveBeenCalledWith({
    name: "Loa",
    role: "",
    soul: "",
    harness: "claude-code",
    internet: null,
    size: "",
    sessionFiles: false,
    model: "",
    workerModel: "",
    workspaceKind: "",
    look: JSON.stringify(BOT_CHARACTERS[BOT_CHARACTERS.length - 1]!.look),
  });
});

test("makes nothing from an empty name", async () => {
  const { core, createBot } = pc({ login: loggedIn });
  render(<App core={core} />);
  await heading("Name your first bot");

  fill("Name", "   ");
  fireEvent.submit(screen.getByLabelText("Name"));

  await act(async () => {});
  expect(createBot).not.toHaveBeenCalled();
});

test("turns the bot service on itself where it is off, then makes the bot", async () => {
  let on = false;
  const startService = vi.fn<Core["startService"]>(async () => {
    on = true;
    return { outcome: StartOutcome.Started, detail: "" };
  });
  const { core, createBot } = pc({
    login: loggedIn,
    startService,
    listBots: async () =>
      on
        ? {
            state: ListingState.ListingRead,
            bots: [],
            detail: "",
            user: "",
            daemonOlder: false,
          }
        : {
            state: ListingState.ListingDown,
            bots: [],
            detail: "connection refused",
            user: "",
            daemonOlder: false,
          },
  });
  render(<App core={core} />);

  // Not the screen of a service turned off: nothing has run yet.
  await heading("Name your first bot");
  expect(screen.queryByText("The bot service on this PC is off")).toBeNull();

  fill("Name", "Loa");
  fireEvent.submit(screen.getByLabelText("Name"));

  await waitFor(() => expect(createBot).toHaveBeenCalledTimes(1));
  expect(startService).toHaveBeenCalledTimes(1);
});

test("says the service is to be turned on, not back on, where it does not start", async () => {
  const { core, createBot } = pc({
    startService: async () => ({ outcome: StartOutcome.Refused, detail: "" }),
    listBots: async () => ({
      state: ListingState.ListingDown,
      bots: [],
      detail: "connection refused",
      user: "",
      daemonOlder: false,
    }),
  });
  render(<App core={core} />);
  await heading("Name your first bot");

  fill("Name", "Loa");
  fireEvent.submit(screen.getByLabelText("Name"));

  expect(await heading("Turn on the bot service")).toBeDefined();
  expect(screen.getByRole("button", { name: "Turn on" })).toBeDefined();
  expect(createBot).not.toHaveBeenCalled();
});

test("asks for the Claude sign-in only after the bot is made, and only where it is missing", async () => {
  const login: Core["login"] = async () => ({
    state: LoginState.LoginRead,
    detail: "",
    login: { harness: "claude-code", state: "missing" },
  });
  const { core, createBot } = pc({ login });
  render(<App core={core} />);
  await heading("Name your first bot");
  expect(
    screen.queryByRole("button", { name: "Sign in to Claude" }),
  ).toBeNull();

  fill("Name", "Loa");
  fireEvent.submit(screen.getByLabelText("Name"));

  await heading("Sign in to Claude, and Loa can start");
  expect(createBot).toHaveBeenCalledTimes(1);
  expect(
    await screen.findByRole("button", { name: "Sign in to Claude" }),
  ).toBeDefined();
  click("Later");
  expect(await screen.findByLabelText("Message to Loa")).toBeDefined();
});

test("makes nothing from an Enter that only ends a Hangul composition", async () => {
  const { core, createBot } = pc({ login: loggedIn });
  render(<App core={core} />);
  await heading("Name your first bot");

  const field = screen.getByLabelText("Name");
  fill("Name", "로");
  fireEvent.keyDown(field, { key: "Enter", keyCode: 229 });
  fireEvent.submit(field);
  fill("Name", "로아");
  expect(createBot).not.toHaveBeenCalled();

  fireEvent.keyDown(field, { key: "Enter", keyCode: 13 });
  fireEvent.submit(field);
  await vi.waitFor(() => expect(createBot).toHaveBeenCalledTimes(1));
  expect(createBot.mock.calls[0]![0].name).toBe("로아");
});

test("lets the first bot's workspace sign-in wait until later", async () => {
  const { core, createBot } = pc({
    workspaceDefault: async () => "microvm" as never,
  });
  render(<App core={core} />);
  await heading("Name your first bot");

  fill("Name", "Loa");
  fireEvent.submit(screen.getByLabelText("Name"));

  await heading("Sign in to Claude for Loa");
  expect(createBot).toHaveBeenCalledTimes(1);
  click("Later");
  expect(await screen.findByLabelText("Message to Loa")).toBeDefined();
});

test("asks for a name and what it is for before it creates", async () => {
  render(<App core={pc().core} />);
  await roleCard();
  const create = () =>
    screen.getByRole<HTMLButtonElement>("button", { name: "Create bot" });
  expect(create().disabled).toBe(true);

  fill("Name", "Loa");
  expect(create().disabled).toBe(true);
  fill("Instructions", "Plans my week");

  expect(create().disabled).toBe(false);
});

test("sends the sites and the file choice of More settings", async () => {
  const { core, createBot } = pc();
  render(<App core={core} />);
  await roleCard();
  expect(screen.queryByLabelText("Other sites it may reach")).toBeNull();

  click("More settings");
  fill("Other sites it may reach", "github.com, example.com\n");
  fireEvent.click(
    screen.getByRole("checkbox", {
      name: "Keep its files and memory between tasks",
    }),
  );
  fill("Name", "Loa");
  fill("Instructions", "Plans my week");
  click("Create bot");

  await screen.findByLabelText("Message to Loa");
  expect(createBot.mock.calls[0]![0]).toMatchObject({
    internet: ["api.anthropic.com", "github.com", "example.com"],
    sessionFiles: true,
  });
});

test("offers the engines this PC holds and sends the one picked", async () => {
  const { core, createBot } = pc();
  render(<App core={core} />);
  await roleCard();

  click("More settings");
  const select = screen.getByLabelText<HTMLSelectElement>("Engine");
  expect(
    Array.from(select.options).map((option) => option.textContent),
  ).toEqual(["Claude Code", "Codex"]);
  fireEvent.change(select, { target: { value: "codex" } });
  fill("Name", "Loa");
  fill("Instructions", "Plans my week");
  click("Create bot");

  await screen.findByLabelText("Message to Loa");
  expect(createBot.mock.calls[0]![0]).toMatchObject({ harness: "codex" });
});

const held = (...ids: string[]) =>
  catalog.map((each) => ({ ...each, installed: ids.includes(each.id) }));

test("makes the bot on the one engine this PC holds, with no Claude sign-in", async () => {
  const { core, createBot } = pc({ engines: async () => held("codex") });
  render(<App core={core} />);
  await roleCard();

  await waitFor(() => expect(screen.queryByText("Claude login")).toBeNull());
  fill("Name", "Loa");
  fill("Instructions", "Plans my week");
  click("Create bot");

  await screen.findByLabelText("Message to Loa");
  expect(createBot.mock.calls[0]![0]).toMatchObject({ harness: "codex" });
});

test("shows and sends the first engine this PC holds where Claude Code is not one", async () => {
  const { core, createBot } = pc({
    engines: async () => held("codex", "opencode"),
  });
  render(<App core={core} />);
  await roleCard();

  click("More settings");
  const select = await screen.findByLabelText<HTMLSelectElement>("Engine");
  expect(
    Array.from(select.options).map((option) => option.textContent),
  ).toEqual(["Codex", "opencode"]);
  expect(select.value).toBe("codex");
  fill("Name", "Loa");
  fill("Instructions", "Plans my week");
  click("Create bot");

  await screen.findByLabelText("Message to Loa");
  expect(createBot.mock.calls[0]![0]).toMatchObject({ harness: "codex" });
});

test("keeps the card and says why a bot was not created", async () => {
  const createBot = async () => {
    throw new Error("the daemon cannot be asked now");
  };
  render(<App core={pc({ createBot }).core} />);
  await roleCard();

  fill("Name", "Loa");
  fill("Instructions", "Plans my week");
  click("Create bot");

  expect((await screen.findByRole("alert")).textContent).toBe(
    "Couldn’t create the bot: the daemon cannot be asked now",
  );
  expect(screen.getByRole("button", { name: "Create bot" })).toBeDefined();
});

test("offers this PC's Claude login, or signing in with another account", async () => {
  const startLogin = vi.fn<Core["startLogin"]>(loggedIn);
  render(<App core={pc({ login: loggedIn, startLogin }).core} />);
  await roleCard();

  const own = await screen.findByRole<HTMLInputElement>("radio", {
    name: /Use this PC’s login/,
  });
  expect(own.checked).toBe(true);
  expect(screen.getByText("sam@example.com")).toBeDefined();
  expect(
    screen.queryByRole("button", { name: "Sign in to Claude" }),
  ).toBeNull();

  fireEvent.click(
    screen.getByRole("radio", { name: "Sign in with another account" }),
  );
  await act(async () => click("Sign in to Claude"));

  expect(startLogin).toHaveBeenCalled();
});

test("adds another Claude account to this PC's login where the place keeps accounts", async () => {
  const startLogin = vi.fn<Core["startLogin"]>(loggedIn);
  const startAccountLogin = vi.fn<Core["startAccountLogin"]>(async () => ({
    state: LoginState.LoginRead,
    detail: "",
    login: { harness: "claude-code", state: "loggedIn" },
  }));
  const { core } = pc({
    login: loggedIn,
    startLogin,
    startAccountLogin,
    listAccounts: async () => ({
      state: AccountsState.AccountsRead,
      accounts: [],
      detail: "",
    }),
  });
  render(<App core={core} />);
  await roleCard();

  await screen.findByRole("radio", { name: /Use this PC’s login/ });
  fireEvent.click(
    screen.getByRole("radio", { name: "Sign in with another account" }),
  );
  await act(async () => click("Sign in to Claude"));

  expect(startAccountLogin).toHaveBeenCalledWith("claude-code", "new");
  expect(startLogin).not.toHaveBeenCalled();
});

test("leads a Codex bot's owner to the AI accounts of Settings", async () => {
  const { core } = pc({ engines: async () => held("codex") });
  render(<App core={core} />);
  await roleCard();

  expect(
    await screen.findByText(/This bot works on this PC’s Codex account\./),
  ).toBeDefined();
  expect(
    screen.queryByRole("radio", { name: /Use this PC’s login/ }),
  ).toBeNull();

  fireEvent.click(screen.getByRole("button", { name: "Open AI accounts" }));
  await heading("AI accounts");
});

test("waits for a Claude sign-in where this PC has none", async () => {
  const login: Core["login"] = async () => ({
    state: LoginState.LoginRead,
    detail: "",
    login: { harness: "claude-code", state: "missing" },
  });
  render(<App core={pc({ login }).core} />);
  await roleCard();

  await screen.findByRole("button", { name: "Sign in to Claude" });
  fill("Name", "Loa");
  fill("Instructions", "Plans my week");

  await waitFor(() =>
    expect(
      screen.getByRole<HTMLButtonElement>("button", { name: "Create bot" })
        .disabled,
    ).toBe(true),
  );
});

test("makes a later bot with the same card, from Bots", async () => {
  render(<App core={stubCore({ participants: async () => [loa, owner] })} />);
  await heading("Loa");
  toMenu("My bots");
  fireEvent.click(
    (await screen.findAllByRole("button", { name: "New bot" }))[0],
  );

  await heading("New bot");
  expect(screen.getByText("Role")).toBeDefined();
  expect(screen.getByRole("button", { name: "Create bot" })).toBeDefined();

  click("Cancel");
  await screen.findByText("No bots on this PC yet");
});

test("draws a bot's saved look in the chats and saves a new one", async () => {
  let kept = loa;
  const setLook = vi.fn<HubCore["setLook"]>(async (_id, look) => {
    kept = { ...kept, look };
  });
  render(
    <App
      core={stubCore({
        participants: async () => [kept, owner],
        setLook,
        listBots: async () => ({
          state: ListingState.ListingRead,
          bots: [
            {
              name: "loa",
              origin: Origin.OriginFile,
              owner: "",
              revision: "",
              role: "",
              harness: "claude-code",
              model: "",
              stopped: false,
              stopping: false,
              activity: { finished: [] },
              available: {
                status: "True",
                reason: "Available",
                since: "2026-12-11T10:00:00Z",
              },
              fault: Fault.NoFault,
            },
          ],
          detail: "",
          user: "",
          daemonOlder: false,
        }),
      })}
    />,
  );
  // The chat list draws again once the chats are read.
  const row = await waitFor(() =>
    within(screen.getByRole("list", { name: "Chats" })).getByRole("button", {
      name: /^(?!Manage).*Loa/,
    }),
  );
  expect(layers(row)).toEqual(["body-teal", "head-cap"]);

  toMenu("My bots");
  fireEvent.click(
    await within(await screen.findByRole("table")).findByRole("button", {
      name: /^Loa/,
    }),
  );
  fireEvent.mouseDown(screen.getByRole("tab", { name: "Settings" }));
  fireEvent.click(screen.getByRole("button", { name: "Instructions" }));
  fireEvent.click(await screen.findByRole("button", { name: "Change look" }));
  fireEvent.click(screen.getByRole("radio", { name: "Rose" }));
  await act(async () => click("Save look"));

  expect(setLook).toHaveBeenCalledWith(
    "loa",
    JSON.stringify({ color: "rose", head: "cap", face: null, tool: null }),
  );
  expect(screen.getByRole("button", { name: "Change look" })).toBeDefined();
  expect(layers(screen.getByRole("main"))).toContain("body-rose");
});

test("makes the assistant on the model chosen, and on none by default", async () => {
  const { core, createBot } = pc({ login: loggedIn });
  render(<App core={core} />);
  await roleCard();
  fill("Name", "Loa");
  fill("Instructions", "Plans my week");

  fireEvent.click(screen.getByRole("button", { name: "More settings" }));
  const model = screen.getByRole("combobox", { name: "Model" });
  expect(model.textContent).toBe("Claude Code’s own");
  fireEvent.click(model);
  expect(
    within(screen.getByRole("listbox"))
      .getAllByRole("option")
      .map((option) => option.textContent),
  ).toEqual(["Claude Code’s own", "Claude Opus 5.5", "Claude Sonnet 5.5"]);
  fireEvent.click(screen.getByRole("option", { name: "Claude Sonnet 5.5" }));
  click("Create bot");

  await screen.findByLabelText("Message to Loa");
  expect(createBot).toHaveBeenCalledWith(
    expect.objectContaining({
      harness: "claude-code",
      model: "claude-sonnet-5-5",
    }),
  );
});

test("offers no model where the engine lists none", async () => {
  const { core } = pc({
    login: loggedIn,
    engines: async () => catalog.filter((each) => each.id === "codex"),
  });
  render(<App core={core} />);
  await roleCard();

  fireEvent.click(screen.getByRole("button", { name: "More settings" }));

  expect(screen.queryByRole("combobox", { name: "Model" })).toBeNull();
});

test("sends the model its tasks run on apart from the bot's own", async () => {
  const { core, createBot } = pc({ login: loggedIn });
  render(<App core={core} />);
  await roleCard();
  fill("Name", "Loa");
  fill("Instructions", "Plans my week");

  fireEvent.click(screen.getByRole("button", { name: "More settings" }));
  const worker = screen.getByRole("combobox", { name: "Model for its tasks" });
  expect(worker.textContent).toBe("Same as its model");
  fireEvent.click(screen.getByRole("combobox", { name: "Model" }));
  fireEvent.click(screen.getByRole("option", { name: "Claude Opus 5.5" }));
  fireEvent.click(worker);
  expect(
    within(screen.getByRole("listbox"))
      .getAllByRole("option")
      .map((option) => option.textContent),
  ).toEqual(["Same as its model", "Claude Opus 5.5", "Claude Sonnet 5.5"]);
  fireEvent.click(screen.getByRole("option", { name: "Claude Sonnet 5.5" }));
  click("Create bot");

  await screen.findByLabelText("Message to Loa");
  expect(createBot).toHaveBeenCalledWith(
    expect.objectContaining({
      model: "claude-opus-5-5",
      workerModel: "claude-sonnet-5-5",
    }),
  );
});

test("sends no worker model where none is picked", async () => {
  const { core, createBot } = pc({ login: loggedIn });
  render(<App core={core} />);
  await roleCard();
  fill("Name", "Loa");
  fill("Instructions", "Plans my week");
  click("Create bot");

  await screen.findByLabelText("Message to Loa");
  expect(createBot).toHaveBeenCalledWith(
    expect.objectContaining({ workerModel: "" }),
  );
});

test("clears the models picked when the engine changes", async () => {
  const { core, createBot } = pc({ login: loggedIn });
  render(<App core={core} />);
  await roleCard();
  fill("Name", "Loa");
  fill("Instructions", "Plans my week");

  fireEvent.click(screen.getByRole("button", { name: "More settings" }));
  fireEvent.change(screen.getByRole("combobox", { name: "Model" }), {
    target: { value: "claude-opus-5-5" },
  });
  fireEvent.change(
    screen.getByRole("combobox", { name: "Model for its tasks" }),
    { target: { value: "claude-sonnet-5-5" } },
  );
  const engine = screen.getByLabelText<HTMLSelectElement>("Engine");
  fireEvent.change(engine, { target: { value: "codex" } });
  fireEvent.change(engine, { target: { value: "claude-code" } });

  expect(
    screen.getByRole<HTMLSelectElement>("combobox", { name: "Model" }).value,
  ).toBe("");
  expect(
    screen.getByRole<HTMLSelectElement>("combobox", {
      name: "Model for its tasks",
    }).value,
  ).toBe("");
  click("Create bot");
  await screen.findByLabelText("Message to Loa");
  expect(createBot).toHaveBeenCalledWith(
    expect.objectContaining({ model: "", workerModel: "" }),
  );
});

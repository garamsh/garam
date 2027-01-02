import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  within,
  waitFor,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { Origin } from "../../bindings/github.com/garamsh/garam/bot/api/daemon/v1alpha1";
import { EngineSetting } from "./EngineSetting";
import {
  type Bot,
  type BotSettings,
  type Core,
  Fault,
  LoginState,
} from "../core/place";
import { stubCore } from "../testing/stubCore";
import { botSettings, catalog } from "../testing/stubSettings";

afterEach(cleanup);

// A place holding one Bot, whose engine the core changes as its own
// does.
function fake(first: BotSettings, over: Partial<Core> = {}) {
  let bot = first;
  const setEngine = vi.fn<Core["setEngine"]>(async (_, harness) => {
    bot = {
      ...bot,
      settings: {
        ...bot.settings,
        definition: { ...bot.settings.definition, harness },
      },
    };
  });
  return {
    setEngine,
    core: stubCore({ readBot: async () => bot, setEngine, ...over }),
  };
}

const changed = vi.fn();

const AT = "2026-12-05T14:02:00";

const busy: Bot = {
  name: "reviewer",
  owner: "cluster",
  origin: Origin.OriginAPI,
  revision: "1",
  role: "Reviews pull requests",
  harness: "claude-code",
  model: "",
  stopped: false,
  stopping: false,
  available: { status: "True", reason: "Available", since: AT },
  fault: Fault.NoFault,
  activity: {
    current: { summary: "Reviewing PR #412", startedAt: AT },
    finished: [],
  },
};

const idle: Bot = { ...busy, activity: { finished: [] } };

const open = async (core: Core, bot = busy) => {
  await act(async () => {
    render(
      <EngineSetting
        core={core}
        bot={bot}
        now={Date.parse(AT)}
        changed={changed}
      />,
    );
  });
};

const select = () =>
  screen.getByRole<HTMLSelectElement>("combobox", { name: "Engine" });

const pick = (engine: string) =>
  act(async () => {
    fireEvent.change(select(), { target: { value: engine } });
  });

const press = (name: string) =>
  act(async () => {
    fireEvent.click(screen.getByRole("button", { name }));
  });

const dialog = () => screen.getByRole("alertdialog");

const options = () =>
  screen.getAllByRole("option").map((option) => option.textContent);

test("only shows the engine where the core reports no other", async () => {
  await open(fake(botSettings(), { engines: async () => [catalog[0]!] }).core);

  expect(screen.getByRole("definition").textContent).toBe("Claude Code");
  expect(screen.queryByRole("combobox")).toBeNull();
});

test("names the choice Engine and describes what a change does", async () => {
  await open(fake(botSettings()).core);

  const hint = select().getAttribute("aria-describedby")!;
  expect(document.getElementById(hint)?.textContent).toBe(
    "Changing it waits for the bot’s current task, then restarts the bot.",
  );
});

test("lists every engine of the catalog and what each lacks", async () => {
  await open(fake(botSettings()).core);

  expect(options()).toEqual([
    "Claude Code",
    "Codex",
    "opencode (not installed)",
    "Antigravity (not ready yet)",
    "pi (not ready yet)",
  ]);
  const disabled = screen
    .getAllByRole<HTMLOptionElement>("option")
    .filter((option) => option.disabled)
    .map((option) => option.value);
  expect(disabled).toEqual(["opencode", "antigravity", "pi"]);
});

test("offers no engine the catalog names no host for, installed or not", async () => {
  const engines = async () =>
    catalog.map((each) => ({ ...each, installed: true }));
  await open(fake(botSettings(), { engines }).core);

  const off = screen
    .getAllByRole<HTMLOptionElement>("option")
    .filter((option) => option.disabled);
  expect(off.map((option) => option.textContent)).toEqual([
    "Antigravity (not ready yet)",
    "pi (not ready yet)",
  ]);
});

test("marks Claude Code not signed in where the place has no login", async () => {
  await open(
    fake(botSettings("codex"), {
      login: async () => ({
        state: LoginState.LoginRead,
        detail: "",
      }),
    }).core,
  );

  expect(options()[0]).toBe("Claude Code (not signed in)");
});

test("changes the engine through the core and keeps the screen's choice", async () => {
  const { core, setEngine } = fake(botSettings());
  await open(core);

  await pick("codex");
  await press("Change engine");

  expect(setEngine).toHaveBeenCalledWith("reviewer", "codex");
  expect(changed).toHaveBeenCalled();
  expect(screen.queryByRole("alertdialog")).toBeNull();
  expect(select().value).toBe("codex");
});

test("tells how the chosen engine signs in", async () => {
  await open(fake(botSettings()).core);

  await pick("codex");

  expect(dialog().textContent).toContain(
    "Sign in to Codex first, under AI accounts in Settings.",
  );
  expect(dialog().textContent).not.toContain("codex login");
});

test("tells to sign in to Claude Code where the place has no login", async () => {
  await open(
    fake(botSettings("codex"), {
      login: async () => ({ state: LoginState.LoginRead, detail: "" }),
    }).core,
  );

  await pick("claude-code");

  expect(dialog().textContent).toContain("Sign in to Claude Code first");
});

test("says that opencode runs on a model key, and names no sign-in", async () => {
  await open(
    fake(botSettings(), {
      engines: async () =>
        catalog.map((each) => ({ ...each, installed: true })),
    }).core,
  );

  await pick("opencode");

  expect(dialog().textContent).toContain(
    "opencode runs on a model key, not on your login.",
  );
  expect(dialog().textContent).not.toContain("Sign in");
});

test("gives no sign-in hint for Claude Code where the place is signed in", async () => {
  await open(fake(botSettings("codex")).core);

  await pick("claude-code");

  expect(dialog().textContent).not.toContain("Sign in");
});

test.each([
  [
    "busy",
    busy,
    "Changing the engine waits for this task to end, then restarts the bot.",
    "Reviewing PR #412",
  ],
  ["idle", idle, "Changing the engine restarts the bot.", "no task"],
])("asks before changing a %s bot", async (_, bot, warning, doing) => {
  const { core, setEngine } = fake(botSettings());
  await open(core, bot);

  await pick("codex");

  expect(within(dialog()).getByText(warning)).toBeTruthy();
  expect(dialog().textContent).toContain(doing);
  expect(setEngine).not.toHaveBeenCalled();

  await press("Cancel");

  expect(setEngine).not.toHaveBeenCalled();
  expect(select().value).toBe("claude-code");
});

test.each([
  ["read from a file", { origin: Origin.OriginFile }],
  ["owned by another", { owner: "garam" }],
])("offers no change to a bot %s", async (_, over) => {
  await open(fake(botSettings("codex", over)).core);

  expect(screen.getByRole("definition").textContent).toBe("Codex");
  expect(screen.queryByRole("combobox")).toBeNull();
});

test("shows an engine the catalog lacks as it is", async () => {
  await open(fake(botSettings("other-engine")).core);

  expect(options()[0]).toBe("other-engine");
});

test("says why a change failed", async () => {
  const { core } = fake(botSettings(), {
    setEngine: async () => {
      throw new Error("the place is down");
    },
  });
  await open(core);

  await pick("codex");
  await press("Change engine");

  expect(screen.getByRole("alert").textContent).toBe(
    "Couldn’t change the engine: the place is down",
  );
});

test("says why the engine could not be read", async () => {
  await open(
    stubCore({
      readBot: async () => {
        throw new Error("the place is down");
      },
    }),
  );

  expect(screen.getByRole("alert").textContent).toBe(
    "Couldn’t read the engine: the place is down",
  );
});

test("cannot be changed while the bot is pausing, and says why", async () => {
  await open(fake(botSettings()).core, { ...busy, stopping: true });

  expect(select().disabled).toBe(true);
  const hint = select().getAttribute("aria-describedby")!;
  expect(document.getElementById(hint)?.textContent).toContain(
    "The bot is pausing, so it can’t be changed now.",
  );
});

test.each([
  [false, "not installed", "Codex isn’t installed on this PC."],
  [
    true,
    "bots can’t use it",
    "Codex isn’t where garam’s bots can use it on this PC.",
  ],
])(
  "says what a bot's engine lacks on this PC (elsewhere %s)",
  async (elsewhere, option, note) => {
    const engines = async () =>
      catalog.map((each) =>
        each.id === "codex"
          ? { ...each, installed: false, missing: ["codex"], elsewhere }
          : each,
      );

    await open(fake(botSettings(), { engines }).core);
    expect(
      screen.getByRole("option", { name: `Codex (${option})` }),
    ).toBeDefined();
    expect(screen.queryByText(note)).toBeNull();
    cleanup();

    await open(fake(botSettings("codex"), { engines }).core);
    expect(screen.getByRole("status").textContent).toBe(note);
  },
);

test("fetches an engine of a Mac before the bot is changed to it", async () => {
  let installed = false;
  const fetching = fake(botSettings(), {
    engines: async () =>
      catalog.slice(0, 2).map((each) => ({
        ...each,
        fetched: true,
        installed: each.id === "claude-code" || installed,
      })),
    engineFetches: async () => [
      {
        harness: "codex",
        installed,
        size: 120_000_000,
        fetching: false,
        done: 0,
        failure: "",
        maker: "Anthropic",
        license: "Their terms",
        terms: "https://example.com/terms",
      },
    ],
    fetchEngine: async () => {
      installed = true;
    },
  });
  await open(fetching.core, idle);
  expect(options()).toEqual(["Claude Code", "Codex (needs download)"]);

  await pick("codex");
  expect(screen.queryByRole("alertdialog")).toBeNull();
  await press("Download");
  await screen.findByText("Downloaded. You can now switch this bot to it.");
  expect(screen.queryByRole("alertdialog")).toBeNull();
  expect(fetching.setEngine).not.toHaveBeenCalled();

  await press("Change engine");
  expect(dialog()).toBeDefined();
});

test("takes back an engine of a Mac chosen and not fetched", async () => {
  const fetching = fake(botSettings(), {
    engines: async () =>
      catalog.slice(0, 2).map((each) => ({
        ...each,
        fetched: true,
        installed: each.id === "claude-code",
      })),
    engineFetches: async () => [
      {
        harness: "codex",
        installed: false,
        size: 120_000_000,
        fetching: false,
        done: 0,
        failure: "",
        maker: "OpenAI",
        license: "Their terms",
        terms: "https://example.com/terms",
      },
    ],
  });
  await open(fetching.core, idle);
  await pick("codex");

  await press("Cancel");

  await waitFor(() =>
    expect(screen.queryByRole("group", { name: "Codex" })).toBeNull(),
  );
  expect(fetching.setEngine).not.toHaveBeenCalled();
});

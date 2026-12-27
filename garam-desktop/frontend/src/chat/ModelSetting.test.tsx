import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { Origin } from "../../bindings/github.com/garamsh/garam/bot/api/daemon/v1alpha1";
import { SecretKind, SecretProvider } from "../core/hub";
import { ModelSetting } from "./ModelSetting";
import { type Bot, type BotSettings, type Core, Fault } from "../core/place";
import { stubCore } from "../testing/stubCore";
import { botSettings, catalog } from "../testing/stubSettings";

afterEach(cleanup);

// jsdom lays nothing out; the model list asks for both.
globalThis.ResizeObserver = class {
  observe() {}
  unobserve() {}
  disconnect() {}
};
Element.prototype.scrollIntoView = () => {};

const withModel = (model: string, over: Partial<BotSettings> = {}) => {
  const first = botSettings("claude-code", over);
  return {
    ...first,
    settings: {
      ...first.settings,
      definition: { ...first.settings.definition, model },
    },
  };
};

// A place holding one Bot, whose model the core changes as its own does.
function fake(first: BotSettings, over: Partial<Core> = {}) {
  let bot = first;
  const setModel = vi.fn<Core["setModel"]>(async (_, model) => {
    bot = {
      ...bot,
      settings: {
        ...bot.settings,
        definition: { ...bot.settings.definition, model },
      },
    };
  });
  return {
    setModel,
    core: stubCore({ readBot: async () => bot, setModel, ...over }),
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

const open = async (core: Core) => {
  await act(async () => {
    render(
      <ModelSetting
        core={core}
        bot={busy}
        called="Ada"
        now={Date.parse(AT)}
        changed={changed}
      />,
    );
  });
};

const picker = () => screen.getByRole("combobox", { name: "Model" });

const unfold = () =>
  act(async () => {
    fireEvent.click(picker());
  });

const pick = async (name: string) => {
  await unfold();
  await act(async () => {
    fireEvent.click(screen.getByRole("option", { name: new RegExp(name) }));
  });
};

const press = (name: string) =>
  act(async () => {
    fireEvent.click(screen.getByRole("button", { name }));
  });

const options = () =>
  screen.getAllByRole("option").map((option) => option.textContent);

test("lists the engine's own and each model the engine offers", async () => {
  await open(fake(botSettings()).core);

  expect(picker().textContent).toContain("Claude Code’s own");
  await unfold();
  expect(options()).toEqual([
    "Claude Code’s own",
    "Claude Opus 5.5",
    "Claude Sonnet 5.5",
  ]);
});

test("offers only what the bot's model key allows, with no model of the engine's own", async () => {
  const secrets: Core["secrets"] = async () => [
    {
      id: "claude",
      name: "Claude key",
      kind: SecretKind.KindModel,
      provider: SecretProvider.ProviderAnthropic,
      allowedModels: ["claude-opus-5-5"],
      limits: { tokensPerDay: 0 },
      sites: [],
      uses: [{ bot: "reviewer", usage: [], spent: false }],
      unread: false,
    },
  ];
  await open(fake(botSettings(), { secrets }).core);

  await unfold();
  expect(options()).toEqual(["Claude Opus 5.5"]);
});

test("offers an opencode bot the models of each provider's key it was given, and none of its own", async () => {
  const key = (provider: SecretProvider, bot: string, model: string) => ({
    id: `${provider}-${bot}`,
    name: "A key",
    kind: SecretKind.KindModel,
    provider,
    allowedModels: [model],
    limits: { tokensPerDay: 0 },
    sites: [],
    uses: [{ bot, usage: [], spent: false }],
    unread: false,
  });
  await open(
    fake(botSettings("opencode"), {
      secrets: async () => [
        key(SecretProvider.ProviderAnthropic, "other", "claude-sonnet-5-5"),
        key(SecretProvider.ProviderAnthropic, "reviewer", "claude-opus-5-5"),
        key(SecretProvider.ProviderOpenAI, "reviewer", "gpt-9"),
      ],
    }).core,
  );

  await unfold();
  expect(options()).toEqual([
    "Claude Opus 5.5",
    "openai/gpt-9",
    "big-pickle",
    "one-free",
  ]);
});

test("offers an opencode bot given no key the models it can choose a key for", async () => {
  await open(fake(botSettings("opencode")).core);

  await unfold();
  expect(options()).toEqual([
    "Claude Opus 5.5",
    "Claude Sonnet 5.5",
    "big-pickle",
    "one-free",
  ]);
});

const opencodeOn = (model: string, workerModel = "") => {
  const first = botSettings("opencode");
  return {
    ...first,
    settings: {
      ...first.settings,
      definition: { ...first.settings.definition, model, workerModel },
    },
  };
};

test("says of a free model that it needs no key and what may be done with the words", async () => {
  const { core, setModel } = fake(opencodeOn("anthropic/claude-opus-5-5"));
  await open(core);

  await pick("big-pickle");

  expect(screen.getByRole("alertdialog").textContent).toContain(
    "This model is free and needs no key. Its provider may use what is said with it to improve the model.",
  );
  await press("Change model");
  expect(setModel).toHaveBeenCalledWith("reviewer", "opencode/big-pickle");
});

test("asks about the bot by the name it is shown under", async () => {
  await open(fake(opencodeOn("anthropic/claude-opus-5-5")).core);

  await pick("big-pickle");

  expect(screen.getByRole("alertdialog").textContent).toContain(
    "Change Ada to ",
  );
});

test("offers beside a model for its tasks only those reached the same way", async () => {
  await open(fake(opencodeOn("opencode/big-pickle", "opencode/one-free")).core);

  await unfold();
  expect(options()).toEqual(["big-pickle", "one-free"]);
});

test("says a free model is gone only where opencode said which it has", async () => {
  const bot = opencodeOn("opencode/older-free");
  await open(fake(bot).core);
  expect(screen.getByRole("status").textContent).toBe(
    "older-free can no longer be used.",
  );
  cleanup();

  const engines: Core["engines"] = async () =>
    catalog.map((each) => ({ ...each, keylessKnown: false }));
  await open(fake(bot, { engines }).core);
  expect(screen.queryByRole("status")).toBeNull();
  expect(picker().textContent).toContain("older-free");
});

test("shows nothing for an engine that offers no model and a bot that names none", async () => {
  await open(fake(botSettings("codex")).core);

  expect(screen.queryByText("Model")).toBeNull();
});

test("shows only the model of an engine that offers none, where the bot names one", async () => {
  await open(
    fake(withModel("gpt-9", { settings: botSettings("codex").settings })).core,
  );

  expect(screen.queryByRole("combobox")).toBeNull();
  expect(screen.getByText("gpt-9")).toBeTruthy();
});

test("says that a model the catalog lacks can no longer be used", async () => {
  await open(fake(withModel("claude-old-4")).core);

  expect(picker().textContent).toContain("claude-old-4");
  expect(screen.getByRole("status").textContent).toBe(
    "claude-old-4 can no longer be used.",
  );
});

test("asks first, and changes the model through the core", async () => {
  const { core, setModel } = fake(botSettings());
  await open(core);

  await pick("Claude Opus 5.5");

  expect(setModel).not.toHaveBeenCalled();
  expect(screen.getByRole("alertdialog").textContent).toContain(
    "Changing the model restarts the bot.",
  );
  await press("Change model");

  expect(setModel).toHaveBeenCalledWith("reviewer", "claude-opus-5-5");
  expect(changed).toHaveBeenCalled();
  expect(picker().textContent).toContain("Claude Opus 5.5");
});

test("takes the engine's own again by an empty model", async () => {
  const { core, setModel } = fake(withModel("claude-opus-5-5"));
  await open(core);

  await pick("Claude Code’s own");
  await press("Change model");

  expect(setModel).toHaveBeenCalledWith("reviewer", "");
});

test("changes nothing where the person cancels", async () => {
  const { core, setModel } = fake(botSettings());
  await open(core);

  await pick("Claude Opus 5.5");
  await press("Cancel");

  expect(setModel).not.toHaveBeenCalled();
  expect(screen.queryByRole("alertdialog")).toBeNull();
  expect(picker().textContent).toContain("Claude Code’s own");
});

test("keeps the dialog and says why where the core refuses", async () => {
  await open(
    fake(botSettings(), {
      setModel: async () => {
        throw new Error("the engine does not offer that model");
      },
    }).core,
  );

  await pick("Claude Opus 5.5");
  await press("Change model");

  expect(screen.getByRole("alert").textContent).toContain(
    "the engine does not offer that model",
  );
  expect(screen.getByRole("alertdialog")).toBeTruthy();
});

test("only shows the model of a bot the app may not write", async () => {
  await open(fake(withModel("claude-opus-5-5", { owner: "someone" })).core);

  expect(screen.queryByRole("combobox")).toBeNull();
  expect(screen.getByText("Claude Opus 5.5")).toBeTruthy();
});

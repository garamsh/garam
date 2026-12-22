import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { Origin } from "../bindings/github.com/garamsh/garam/bot/api/daemon/v1alpha1";
import { ModelSetting } from "./ModelSetting";
import { type Bot, type BotSettings, type Core, Fault } from "./place";
import { stubCore } from "./stubCore";
import { botSettings } from "./stubSettings";

afterEach(cleanup);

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
        now={Date.parse(AT)}
        changed={changed}
      />,
    );
  });
};

const select = () =>
  screen.getByRole<HTMLSelectElement>("combobox", { name: "Model" });

const pick = (model: string) =>
  act(async () => {
    fireEvent.change(select(), { target: { value: model } });
  });

const press = (name: string) =>
  act(async () => {
    fireEvent.click(screen.getByRole("button", { name }));
  });

const options = () =>
  screen.getAllByRole("option").map((option) => option.textContent);

test("lists the engine's own and each model the engine offers", async () => {
  await open(fake(botSettings()).core);

  expect(select().value).toBe("");
  expect(options()).toEqual(["Claude Code’s own", "Opus 5.5", "Sonnet 5.5"]);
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
  expect(screen.getByRole("definition").textContent).toBe("gpt-9");
});

test("keeps a model the catalog lacks in the list, as the bot's own", async () => {
  await open(fake(withModel("claude-old-4")).core);

  expect(select().value).toBe("claude-old-4");
  expect(options()).toEqual([
    "Claude Code’s own",
    "claude-old-4",
    "Opus 5.5",
    "Sonnet 5.5",
  ]);
});

test("asks first, and changes the model through the core", async () => {
  const { core, setModel } = fake(botSettings());
  await open(core);

  await pick("claude-opus-5-5");

  expect(setModel).not.toHaveBeenCalled();
  expect(screen.getByRole("alertdialog").textContent).toContain(
    "Changing the model restarts the bot.",
  );
  await press("Change model");

  expect(setModel).toHaveBeenCalledWith("reviewer", "claude-opus-5-5");
  expect(changed).toHaveBeenCalled();
  expect(select().value).toBe("claude-opus-5-5");
});

test("takes the engine's own again by an empty model", async () => {
  const { core, setModel } = fake(withModel("claude-opus-5-5"));
  await open(core);

  await pick("");
  await press("Change model");

  expect(setModel).toHaveBeenCalledWith("reviewer", "");
});

test("changes nothing where the person cancels", async () => {
  const { core, setModel } = fake(botSettings());
  await open(core);

  await pick("claude-opus-5-5");
  await press("Cancel");

  expect(setModel).not.toHaveBeenCalled();
  expect(screen.queryByRole("alertdialog")).toBeNull();
  expect(select().value).toBe("");
});

test("keeps the dialog and says why where the core refuses", async () => {
  await open(
    fake(botSettings(), {
      setModel: async () => {
        throw new Error("the engine does not offer that model");
      },
    }).core,
  );

  await pick("claude-opus-5-5");
  await press("Change model");

  expect(screen.getByRole("alert").textContent).toContain(
    "the engine does not offer that model",
  );
  expect(screen.getByRole("alertdialog")).toBeTruthy();
});

test("only shows the model of a bot the app may not write", async () => {
  await open(fake(withModel("claude-opus-5-5", { owner: "someone" })).core);

  expect(screen.queryByRole("combobox")).toBeNull();
  expect(screen.getByRole("definition").textContent).toBe("Opus 5.5");
});

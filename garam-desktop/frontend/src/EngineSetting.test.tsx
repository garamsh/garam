import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { Origin } from "../bindings/github.com/garamsh/garam/bot/api/daemon/v1alpha1";
import { EngineSetting } from "./EngineSetting";
import type { BotSettings, Core } from "./place";
import { stubCore } from "./stubCore";
import { botSettings } from "./stubSettings";

afterEach(cleanup);

// A place holding one Bot, whose update changes it as the core's does.
function fake(first: BotSettings, over: Partial<Core> = {}) {
  let bot = first;
  const updateBot = vi.fn<Core["updateBot"]>(async (_, settings) => {
    bot = { ...bot, settings };
    return { afterCurrentUnsupported: false };
  });
  return {
    updateBot,
    core: stubCore({ readBot: async () => bot, updateBot, ...over }),
  };
}

const changed = vi.fn();

const open = async (core: Core) => {
  await act(async () => {
    render(<EngineSetting core={core} name="reviewer" changed={changed} />);
  });
};

const pick = (engine: string) =>
  act(async () => {
    fireEvent.change(screen.getByRole("combobox"), {
      target: { value: engine },
    });
  });

const options = () =>
  screen.getAllByRole("option").map((option) => option.textContent);

test("only shows the engine where the core reports no other", async () => {
  await open(fake(botSettings()).core);

  expect(screen.getByRole("definition").textContent).toBe("Claude Code");
  expect(screen.queryByRole("combobox")).toBeNull();
});

test("saves another engine and keeps the rest of the bot", async () => {
  const before = botSettings("other-engine");
  const { core, updateBot } = fake(before);
  await open(core);
  expect(options()).toEqual(["other-engine", "Claude Code"]);

  await pick("claude-code");

  expect(updateBot).toHaveBeenCalledWith("reviewer", {
    ...before.settings,
    definition: { ...before.settings.definition, harness: "claude-code" },
  });
  expect(changed).toHaveBeenCalled();
  expect(screen.getByRole("definition").textContent).toBe("Claude Code");
});

test.each([
  ["read from a file", { origin: Origin.OriginFile }],
  ["owned by another", { owner: "garam" }],
])("offers no change to a bot %s", async (_, over) => {
  await open(fake(botSettings("other-engine", over)).core);

  expect(screen.getByRole("definition").textContent).toBe("other-engine");
  expect(screen.queryByRole("combobox")).toBeNull();
});

test("says the service is too old and keeps the engine", async () => {
  const { core } = fake(botSettings("other-engine"), {
    updateBot: async () => ({ afterCurrentUnsupported: true }),
  });
  await open(core);

  await pick("claude-code");

  expect(screen.getByRole("alert").textContent).toContain("too old");
  expect(screen.getByRole<HTMLSelectElement>("combobox").value).toBe(
    "other-engine",
  );
});

test("says why a change failed", async () => {
  const { core } = fake(botSettings("other-engine"), {
    updateBot: async () => {
      throw new Error("the place is down");
    },
  });
  await open(core);

  await pick("claude-code");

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

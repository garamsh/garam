import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  within,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { Origin } from "../bindings/github.com/garamsh/garam/bot/api/daemon/v1alpha1";
import { EngineSetting } from "./EngineSetting";
import { type Bot, type BotSettings, type Core, Fault } from "./place";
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

const AT = "2026-12-05T14:02:00";

const busy: Bot = {
  name: "reviewer",
  owner: "cluster",
  origin: Origin.OriginAPI,
  revision: "1",
  role: "Reviews pull requests",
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
  await open(fake(botSettings()).core);

  expect(screen.getByRole("definition").textContent).toBe("Claude Code");
  expect(screen.queryByRole("combobox")).toBeNull();
});

test("names the choice Engine and describes what a change does", async () => {
  await open(fake(botSettings("other-engine")).core);

  const hint = select().getAttribute("aria-describedby")!;
  expect(document.getElementById(hint)?.textContent).toBe(
    "Changing it restarts the bot and stops its current task.",
  );
});

test("saves another engine and keeps the rest of the bot", async () => {
  const before = botSettings("other-engine");
  const { core, updateBot } = fake(before);
  await open(core);
  expect(options()).toEqual(["other-engine", "Claude Code"]);

  await pick("claude-code");
  await press("Change engine");

  expect(updateBot).toHaveBeenCalledWith("reviewer", {
    ...before.settings,
    definition: { ...before.settings.definition, harness: "claude-code" },
  });
  expect(changed).toHaveBeenCalled();
  expect(screen.queryByRole("alertdialog")).toBeNull();
  expect(screen.getByRole("definition").textContent).toBe("Claude Code");
});

test.each([
  [
    "busy",
    busy,
    "Changing the engine restarts the bot and stops this task.",
    "Reviewing PR #412",
  ],
  ["idle", idle, "Changing the engine restarts the bot.", "no task"],
])("asks before changing a %s bot", async (_, bot, warning, doing) => {
  const { core, updateBot } = fake(botSettings("other-engine"));
  await open(core, bot);

  await pick("claude-code");

  expect(within(dialog()).getByText(warning)).toBeTruthy();
  expect(dialog().textContent).toContain(doing);
  expect(updateBot).not.toHaveBeenCalled();

  await press("Cancel");

  expect(updateBot).not.toHaveBeenCalled();
  expect(select().value).toBe("other-engine");
});

test("reports a change as made though the bot cannot be read after", async () => {
  let written = false;
  await open(
    stubCore({
      readBot: async () => {
        if (written) throw new Error("the place is down");
        return botSettings("other-engine");
      },
      updateBot: async () => {
        written = true;
        return { afterCurrentUnsupported: false };
      },
    }),
  );
  changed.mockClear();

  await pick("claude-code");
  await press("Change engine");

  expect(screen.queryByRole("alert")).toBeNull();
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
  await press("Change engine");

  expect(screen.getByRole("alert").textContent).toContain("too old");
  await press("Cancel");
  expect(select().value).toBe("other-engine");
});

test("says why a change failed", async () => {
  const { core } = fake(botSettings("other-engine"), {
    updateBot: async () => {
      throw new Error("the place is down");
    },
  });
  await open(core);

  await pick("claude-code");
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

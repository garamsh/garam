import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { Origin } from "../bindings/github.com/garamsh/garam/bot/api/daemon/v1alpha1";
import { BotConnectors } from "./BotConnectors";
import { BotInstructions } from "./BotInstructions";
import { Automations } from "./Automations";
import { type Automation, Every, type Connector, Kind } from "./hub";
import type { Bot, Core } from "./place";
import { Fault } from "./place";
import { botSettings } from "./stubSettings";
import { stubCore } from "./stubCore";

afterEach(cleanup);

const bot: Bot = {
  name: "ada",
  owner: "cluster",
  origin: Origin.OriginAPI,
  revision: "1",
  role: "",
  stopped: false,
  stopping: false,
  activity: { finished: [] },
  available: { status: "True", reason: "Available", since: "" },
  fault: Fault.NoFault,
};

test("saves the instructions through the place", async () => {
  const updateBot = vi.fn(async () => ({ afterCurrentUnsupported: false }));
  const changed = vi.fn();
  const core: Core = {
    ...stubCore(),
    readBot: async () =>
      botSettings("claude-code", {
        settings: {
          ...botSettings().settings,
          definition: {
            role: "",
            instructions: "Be brief.",
            harness: "claude-code",
          },
        },
      }),
    updateBot,
  };
  render(<BotInstructions core={core} bot={bot} changed={changed} />);

  const box = await screen.findByDisplayValue("Be brief.");
  const save = screen.getByRole("button", { name: "Save" });
  expect(save.hasAttribute("disabled")).toBe(true);
  fireEvent.change(box, { target: { value: "Be brief and kind." } });
  fireEvent.click(save);

  await waitFor(() => expect(changed).toHaveBeenCalled());
  expect(updateBot).toHaveBeenCalledWith(
    "ada",
    expect.objectContaining({
      definition: expect.objectContaining({
        instructions: "Be brief and kind.",
      }),
    }),
  );
});

test("shows the instructions of a file's bot without a way to save", async () => {
  const core: Core = {
    ...stubCore(),
    readBot: async () =>
      botSettings("claude-code", { origin: Origin.OriginFile }),
  };
  render(<BotInstructions core={core} bot={bot} changed={() => {}} />);

  await screen.findByLabelText("Instructions");
  expect(screen.queryByRole("button", { name: "Save" })).toBeNull();
});

const connector = (id: string, bots: string[]): Connector => ({
  id,
  name: id,
  serverUrl: "",
  keyringRef: "",
  provider: "",
  bots,
});

test("gives a connector to the bot and takes one back", async () => {
  const giveConnector = vi.fn(async () => {});
  const takeBackConnector = vi.fn(async () => {});
  const core = {
    ...stubCore(),
    connectors: async () => [
      connector("files", []),
      connector("mail", ["ada"]),
    ],
    giveConnector,
    takeBackConnector,
  };
  render(<BotConnectors core={core} bot="ada" />);

  fireEvent.click(await screen.findByRole("button", { name: "Give files" }));
  await waitFor(() =>
    expect(giveConnector).toHaveBeenCalledWith("files", "ada"),
  );
  fireEvent.click(screen.getByRole("button", { name: "Take back mail" }));
  await waitFor(() =>
    expect(takeBackConnector).toHaveBeenCalledWith("mail", "ada"),
  );
});

test("lists only the bot's own automations", async () => {
  const one = (id: string, who: string): Automation => ({
    id,
    bot: who,
    schedule: { every: Every.EveryDay, interval: 0, at: "09:00", days: null },
    text: `${who}'s task`,
    on: true,
    lastFiredAt: null,
    nextAt: null,
  });
  const core = {
    ...stubCore(),
    participants: async () => [
      {
        id: "ada",
        kind: Kind.KindBot,
        name: "Ada",
        role: "",
        soul: "",
        look: "",
      },
      {
        id: "bo",
        kind: Kind.KindBot,
        name: "Bo",
        role: "",
        soul: "",
        look: "",
      },
    ],
    automations: async () => [one("a1", "ada"), one("a2", "bo")],
  };
  render(<Automations core={core} bot="ada" />);

  expect(await screen.findByText("ada's task")).toBeDefined();
  expect(screen.queryByText("bo's task")).toBeNull();
  expect(screen.queryByRole("heading", { name: "Automations" })).toBeNull();
});

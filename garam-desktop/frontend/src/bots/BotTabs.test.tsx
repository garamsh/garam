import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { Origin } from "../../bindings/github.com/garamsh/garam/bot/api/daemon/v1alpha1";
import { BotConnectors } from "./BotConnectors";
import { BotProfile } from "./BotProfile";
import { BotInstructions } from "./BotInstructions";
import { Automations } from "./Automations";
import { type Automation, Every, type Connector, Kind } from "../core/hub";
import type { Bot, Core } from "../core/place";
import { Fault } from "../core/place";
import { botSettings } from "../testing/stubSettings";
import { stubCore } from "../testing/stubCore";

afterEach(cleanup);

const bot: Bot = {
  name: "ada",
  owner: "cluster",
  origin: Origin.OriginAPI,
  revision: "1",
  role: "",
  harness: "claude-code",
  model: "",
  stopped: false,
  stopping: false,
  activity: { finished: [] },
  available: { status: "True", reason: "Available", since: "" },
  fault: Fault.NoFault,
};

test("saves the SOUL through the place and keeps the memory note apart", async () => {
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
            soul: "Be brief.",
            instructions: "Keep your memory.",
            harness: "claude-code",
            model: "",
            workerModel: "",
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
        soul: "Be brief and kind.",
        instructions: "Keep your memory.",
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
    spec: {
      bot: who,
      schedule: { every: Every.EveryDay, interval: 0, at: "09:00", days: null },
      on: true,
      when: { scope: "org", senders: null, contains: null },
      allow: { tools: null, outputs: null },
    },
    instruction: `${who}'s task`,
    status: {
      lastFiredAt: null,
      nextAt: null,
      error: "",
      held: false,
      unchecked: false,
      restart: false,
      checkKey: false,
      address: "",
      waiting: "",
    },
  });
  const core = {
    ...stubCore(),
    participants: async () => [
      {
        id: "ada",
        kind: Kind.KindBot,
        name: "Ada",
        role: "",
        look: "",
      },
      {
        id: "bo",
        kind: Kind.KindBot,
        name: "Bo",
        role: "",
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

test("says why the instructions could not be read", async () => {
  const core: Core = {
    ...stubCore(),
    readBot: async () => {
      throw new Error("the daemon cannot be reached");
    },
  };
  render(<BotInstructions core={core} bot={bot} changed={() => {}} />);

  expect((await screen.findByRole("alert")).textContent).toBe(
    "Couldn’t read the instructions: the daemon cannot be reached",
  );
  expect(screen.queryByRole("button", { name: "Save" })).toBeNull();
});

test("keeps the edit and says why where saving fails", async () => {
  const changed = vi.fn();
  const core: Core = {
    ...stubCore(),
    readBot: async () => botSettings(),
    updateBot: async () => {
      throw new Error("revision is old");
    },
  };
  render(<BotInstructions core={core} bot={bot} changed={changed} />);

  const box = await screen.findByLabelText("Instructions");
  fireEvent.change(box, { target: { value: "New words" } });
  fireEvent.click(screen.getByRole("button", { name: "Save" }));

  expect((await screen.findByRole("alert")).textContent).toBe(
    "Couldn’t save the instructions: revision is old",
  );
  expect((box as HTMLTextAreaElement).value).toBe("New words");
  expect(
    screen.getByRole("button", { name: "Save" }).hasAttribute("disabled"),
  ).toBe(false);
  expect(changed).not.toHaveBeenCalled();
});

test("keeps an unsaved edit while another section is open", async () => {
  const core: Core = { ...stubCore(), readBot: async () => botSettings() };
  render(
    <BotProfile
      name="ada"
      bot={bot}
      now={0}
      core={core}
      changed={() => {}}
      paused={() => {}}
      close={() => {}}
    />,
  );
  const open = (name: string) =>
    fireEvent.click(screen.getByRole("button", { name }));

  open("Instructions");
  const box = await screen.findByRole("textbox", { name: "Instructions" });
  fireEvent.change(box, { target: { value: "Unsaved words" } });
  open("Instructions");
  open("Connectors");
  open("Instructions");

  await waitFor(() =>
    expect(
      (
        screen.getByRole("textbox", {
          name: "Instructions",
        }) as HTMLTextAreaElement
      ).value,
    ).toBe("Unsaved words"),
  );
});

test("says why the connectors could not be read or given", async () => {
  const core = {
    ...stubCore(),
    connectors: async () => [connector("files", [])],
    giveConnector: async () => {
      throw new Error("no keyring");
    },
  };
  render(<BotConnectors core={core} bot="ada" />);

  fireEvent.click(await screen.findByRole("button", { name: "Give files" }));
  expect((await screen.findByRole("alert")).textContent).toBe(
    "Couldn’t give it: no keyring",
  );

  cleanup();
  render(
    <BotConnectors
      core={{
        ...stubCore(),
        connectors: async () => {
          throw new Error("down");
        },
      }}
      bot="ada"
    />,
  );
  expect((await screen.findByRole("alert")).textContent).toBe(
    "Couldn’t read the connectors: down",
  );
});

test("refuses to save, and says why, while the bot is pausing", async () => {
  const updateBot = vi.fn(async () => ({ afterCurrentUnsupported: false }));
  const core: Core = { ...stubCore(), updateBot };
  render(
    <BotInstructions
      core={core}
      bot={{ ...bot, stopping: true }}
      changed={() => {}}
    />,
  );

  const box = await screen.findByLabelText("Instructions");
  fireEvent.change(box, { target: { value: "Changed." } });

  expect(
    screen.getByText(/The bot is pausing, so it can’t be changed now/),
  ).toBeTruthy();
  expect(screen.queryByText(/Saving waits/)).toBeNull();
  const save = screen.getByRole("button", { name: "Save" });
  expect(save.hasAttribute("disabled")).toBe(true);
  fireEvent.click(save);
  expect(updateBot).not.toHaveBeenCalled();
});

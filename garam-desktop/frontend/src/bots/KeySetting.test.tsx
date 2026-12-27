import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { Origin } from "../../bindings/github.com/garamsh/garam/bot/api/daemon/v1alpha1";
import { KeySetting } from "./KeySetting";
import { Kind, type Secret, SecretKind, SecretProvider } from "../core/hub";
import type { Bot, Core } from "../core/place";
import { ConnectorsOpener } from "../lib/connectorsOpener";
import { stubCore } from "../testing/stubCore";
import { botSettings } from "../testing/stubSettings";
import { WorkspaceKind } from "./workspaceKind";
import { Fault } from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/place";

afterEach(cleanup);

// A kind of workspace of a bot's own.
const APART = "microvm" as WorkspaceKind;

const key = (
  id: string,
  provider: SecretProvider,
  ...bots: string[]
): Secret => ({
  id,
  name: id,
  kind: SecretKind.KindModel,
  provider,
  allowedModels: ["claude-sonnet-5-5"],
  limits: { tokensPerDay: 0 },
  sites: [],
  uses: bots.map((bot) => ({ bot, usage: null, spent: false })),
  unread: false,
});

const on = (harness: string) => botSettings(harness);

// The participant ada is, working where the kind says.
const working = (workspaceKind: WorkspaceKind) => async () => [
  {
    id: "ada",
    kind: Kind.KindBot,
    name: "Ada",
    role: "",
    look: "",
    workspaceKind,
  },
];

// A hub holding keys, which records what it is asked to give and take.
function hub(secrets: Secret[], over: Partial<Core> = {}) {
  const calls: string[] = [];
  const core = stubCore({
    readBot: async () => on("claude-code"),
    secrets: async () => secrets,
    giveSecret: async (id, bot) => void calls.push(`give ${id} ${bot}`),
    takeBackSecret: async (id, bot) => void calls.push(`take ${id} ${bot}`),
    ...over,
  });
  return { core, calls };
}

const ada: Bot = {
  name: "ada",
  owner: "cluster",
  origin: Origin.$zero,
  revision: "1",
  role: "",
  harness: "claude-code",
  model: "",
  stopped: false,
  stopping: false,
  activity: { finished: null },
  fault: Fault.$zero,
};

const open = async (
  core: Core,
  connectors?: () => void,
  listed: Partial<Bot> = {},
) => {
  await act(async () => {
    render(
      <ConnectorsOpener.Provider value={connectors}>
        <KeySetting core={core} bot={{ ...ada, ...listed }} />
      </ConnectorsOpener.Provider>,
    );
  });
};

const picker = () =>
  screen.getByRole<HTMLSelectElement>("combobox", { name: "Model key" });

const offered = () => [...picker().options].map((option) => option.textContent);

const choose = async (value: string) => {
  await act(async () => {
    fireEvent.change(picker(), { target: { value } });
  });
};

test("keeps a bot on the account until a key is chosen for it", async () => {
  const { core, calls } = hub([
    key("Work", SecretProvider.ProviderAnthropic),
    key("Other engine", SecretProvider.ProviderOpenAI),
  ]);
  await open(core);

  expect(offered()).toEqual(["This PC’s account", "Work"]);
  expect(picker().value).toBe("");
  expect(calls).toEqual([]);

  await choose("Work");

  expect(calls).toEqual(["give Work ada"]);
});

test("takes a bot's key back when the account is chosen", async () => {
  const { core, calls } = hub([
    key("Work", SecretProvider.ProviderAnthropic, "ada"),
  ]);
  await open(core);
  expect(picker().value).toBe("Work");

  await choose("");

  expect(calls).toEqual(["take Work ada"]);
});

test("leaves an opencode bot its key of another provider", async () => {
  const { core, calls } = hub(
    [
      key("A", SecretProvider.ProviderAnthropic, "ada"),
      key("O", SecretProvider.ProviderOpenAI, "ada"),
      key("B", SecretProvider.ProviderAnthropic),
    ],
    { readBot: async () => on("opencode") },
  );
  await open(core, undefined, { harness: "opencode" });
  expect(offered()).toEqual(["Choose a key", "A", "O", "B"]);

  await choose("B");

  expect(calls).toEqual(["give B ada", "take A ada"]);
});

test("leads to where a key is made where there is none", async () => {
  const connectors = vi.fn();
  await open(hub([]).core, connectors);

  expect(screen.queryByRole("combobox")).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "Add a model key" }));

  expect(connectors).toHaveBeenCalledOnce();
});

test("offers no key for a bot a file declares", async () => {
  const { core } = hub([key("Work", SecretProvider.ProviderAnthropic)], {
    readBot: async () =>
      botSettings("claude-code", { origin: Origin.OriginFile }),
  });
  await open(core, () => {});

  expect(screen.queryByRole("combobox")).toBeNull();
  expect(screen.queryByRole("button")).toBeNull();
});

test("says why a key was not changed, and takes none back", async () => {
  const { core, calls } = hub(
    [
      key("Work", SecretProvider.ProviderAnthropic, "ada"),
      key("New", SecretProvider.ProviderAnthropic),
    ],
    {
      giveSecret: async () => {
        throw new Error("no keyring");
      },
    },
  );
  await open(core);

  await choose("New");

  expect(screen.getByRole("alert").textContent).toContain("no keyring");
  expect(calls).toEqual([]);
  expect(picker().value).toBe("Work");
});

test("offers the keys of the engine a bot is listed on, not of the one read before", async () => {
  const { core } = hub([
    key("Work", SecretProvider.ProviderAnthropic),
    key("Other engine", SecretProvider.ProviderOpenAI),
  ]);

  await open(core, undefined, { harness: "codex" });

  expect(offered()).toEqual(["This PC’s account", "Other engine"]);
});

test("offers no key for a bot with its own workspace", async () => {
  const { core } = hub([key("Work", SecretProvider.ProviderAnthropic)], {
    participants: working(APART),
  });

  await open(core, () => {});

  expect(screen.queryByRole("combobox")).toBeNull();
  expect(screen.queryByRole("button")).toBeNull();
});

test("offers no key for a bot that follows a PC where bots work apart", async () => {
  const { core } = hub([key("Work", SecretProvider.ProviderAnthropic)], {
    workspaceDefault: async () => APART,
  });

  await open(core, () => {});

  expect(screen.queryByRole("combobox")).toBeNull();
});

test("offers a key to a bot on this PC where bots otherwise work apart", async () => {
  const { core } = hub([key("Work", SecretProvider.ProviderAnthropic)], {
    workspaceDefault: async () => APART,
    participants: working(WorkspaceKind.KindHostSandbox),
  });

  await open(core);

  expect(offered()).toEqual(["This PC’s account", "Work"]);
});

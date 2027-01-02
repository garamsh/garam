import { Origin } from "../../bindings/github.com/garamsh/garam/bot/api/daemon/v1alpha1";
import { Lifetime } from "../../bindings/github.com/garamsh/garam/bot/api/declaration/v1alpha1";
import { WorkspaceKind } from "../bots/workspaceKind";
import {
  type BotSettings,
  type Core,
  type Engine,
  SignInKind,
  Advice,
  SwitchOutcome,
} from "../core/place";

// The place's own Bot on Claude Code, for a test to override.
export const botSettings = (
  harness = "claude-code",
  over: Partial<BotSettings> = {},
): BotSettings => ({
  name: "reviewer",
  owner: "cluster",
  origin: Origin.OriginAPI,
  revision: "1",
  stopped: false,
  stopping: false,
  settings: {
    definition: {
      role: "Reviews pull requests",
      soul: "",
      instructions: "",
      harness,
      model: "",
      workerModel: "",
    },
    environment: {
      internet: ["api.anthropic.com"],
      files: Lifetime.LifetimeBot,
      size: "standard",
      image: "",
      runtime: "",
      kind: WorkspaceKind.KindHostSandbox,
    },
  },
  ...over,
});

const engine = (
  id: string,
  name: string,
  company: string,
  command: string,
  installed: boolean,
  signIn = "",
  hosts: string[] | null = null,
  models: Engine["models"] = [],
): Engine => ({
  id,
  name,
  company,
  command,
  installed,
  missing: [],
  elsewhere: false,
  advice: Advice.AdviceNone,
  signIn: signIn
    ? { kind: SignInKind.SignInCommand, command: signIn }
    : { kind: SignInKind.SignInPlace, command: "" },
  hosts,
  models,
  keylessKnown: false,
  fetched: false,
  unfetchable: false,
});

// What the core's catalog holds on a PC with Claude Code and Codex.
export const catalog: Engine[] = [
  engine(
    "claude-code",
    "Claude Code",
    "Anthropic",
    "claude",
    true,
    "",
    ["api.anthropic.com"],
    [
      { id: "claude-opus-5-5", name: "Opus 5.5" },
      { id: "claude-sonnet-5-5", name: "Sonnet 5.5" },
    ],
  ),
  engine("codex", "Codex", "OpenAI", "codex", true, "codex login", [
    "api.openai.com",
  ]),
  {
    ...engine("opencode", "opencode", "", "opencode", false),
    signIn: { kind: SignInKind.SignInKey, command: "" },
    models: [
      { id: "anthropic/claude-opus-5-5", name: "Opus 5.5" },
      { id: "anthropic/claude-sonnet-5-5", name: "Sonnet 5.5" },
      { id: "opencode/big-pickle", name: "big-pickle" },
      { id: "opencode/one-free", name: "one-free" },
    ],
    keylessKnown: true,
  },
  engine("antigravity", "Antigravity", "Google", "agy", false, "agy", []),
  engine("pi", "pi", "", "pi", false, "pi", []),
];

export const stubSettings: Pick<
  Core,
  | "readBot"
  | "updateBot"
  | "engines"
  | "engineFetches"
  | "fetchEngine"
  | "stopFetchingEngine"
  | "setEngine"
  | "setModel"
  | "changePending"
  | "cancelChange"
  | "previewIsolationOff"
  | "turnIsolationOff"
  | "turnIsolationOn"
  | "turnIsolationOffAll"
  | "earlierMode"
  | "endEarlierMode"
  | "dropOwnLogin"
> = {
  previewIsolationOff: async () => ({ outcome: SwitchOutcome.SwitchReady }),
  turnIsolationOff: async () => ({ outcome: SwitchOutcome.Switched }),
  turnIsolationOn: async () => ({ outcome: SwitchOutcome.Switched }),
  turnIsolationOffAll: async () => ({ outcome: SwitchOutcome.Switched }),
  earlierMode: async () => false,
  endEarlierMode: async () => ({ outcome: SwitchOutcome.Switched }),
  dropOwnLogin: async () => {},
  changePending: async () => false,
  cancelChange: async () => {},
  engines: async () => catalog,
  engineFetches: async () => [],
  fetchEngine: async () => {},
  stopFetchingEngine: async () => {},
  setEngine: async () => {},
  setModel: async () => {},
  readBot: async () => botSettings(),
  updateBot: async () => ({ afterCurrentUnsupported: false }),
};

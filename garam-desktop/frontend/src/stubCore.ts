import type { Core } from "./place";
import {
  AdmitOutcome,
  DeveloperOutcome,
  EngineLoginOutcome,
  ListingState,
  MemoryState,
  StartOutcome,
} from "./place";
import { stubAccount } from "./stubAccount";
import { stubCluster } from "./stubCluster";
import { stubCowork } from "./stubCowork";
import { stubHub } from "./stubHub";
import { stubLogin } from "./stubLogin";
import { stubOrganization } from "./stubOrganization";
import { stubRegisteredBots } from "./stubRegisteredBots";
import { stubSettings } from "./stubSettings";
import { stubWorkspace } from "./workspaceKind";

// A whole core with no bot on this PC, for a test to override.
export const stubCore = (over: Partial<Core> = {}): Core => ({
  ...stubAccount,
  ...stubLogin,
  ...stubSettings,
  ...stubHub,
  ...stubOrganization,
  ...stubCowork,
  ...stubRegisteredBots,
  ...stubCluster,
  ...stubWorkspace,
  listBots: async () => ({
    state: ListingState.ListingRead,
    bots: [],
    detail: "",
    user: "",
    daemonOlder: false,
  }),
  daemonStatus: async () => ({
    state: ListingState.ListingRead,
    status: {
      version: "0.1.0",
      kind: "pc",
      providers: [],
      developerModeKnown: true,
      developerMode: false,
    },
    detail: "",
    user: "",
    daemonOlder: false,
  }),
  startService: async () => ({ outcome: StartOutcome.Started, detail: "" }),
  moveSystemState: async () => ({
    outcome: StartOutcome.Started,
    detail: "",
  }),
  startLeavingSystemState: async () => ({
    outcome: StartOutcome.Started,
    detail: "",
  }),
  admit: async () => ({ outcome: AdmitOutcome.Admitted, detail: "" }),
  setDeveloperMode: async () => ({
    outcome: DeveloperOutcome.DeveloperChanged,
    detail: "",
  }),
  importEngineLogin: async () => ({
    outcome: EngineLoginOutcome.EngineLoginImported,
    detail: "",
  }),
  onOpenBot: () => () => {},
  onAccessNotice: () => () => {},
  onRegistrationEnded: () => () => {},
  accessTrouble: async () => [],
  onOpenChat: () => () => {},
  copy: async () => {},
  stop: async () => ({ afterCurrentUnsupported: false }),
  start: async () => {},
  restart: async () => {},
  deleteBot: async () => ({ deleted: true, afterCurrentUnsupported: false }),
  memory: async () => ({
    state: MemoryState.MemoryRead,
    lines: [],
    files: [],
  }),
  forgetMemory: async () => ({ state: MemoryState.MemoryDone }),
  openLink: () => {},
  ...over,
});

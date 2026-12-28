import type { Core } from "../core/place";
import {
  AdmitOutcome,
  DeveloperOutcome,
  ListingState,
  MemoryState,
  StartOutcome,
  SwitchOutcome,
  DeleteStep,
} from "../core/place";
import { stubAccount } from "./stubAccount";
import { stubCowork } from "./stubCowork";
import { stubHub } from "./stubHub";
import { stubLogin } from "./stubLogin";
import { stubOrganization } from "./stubOrganization";
import { stubRegisteredBots } from "./stubRegisteredBots";
import { stubSettings } from "./stubSettings";
import { stubWorkspace } from "../bots/workspaceKind";

// A whole core with no bot on this PC, for a test to override.
export const stubCore = (over: Partial<Core> = {}): Core => ({
  ...stubAccount,
  ...stubLogin,
  ...stubSettings,
  ...stubHub,
  ...stubOrganization,
  ...stubCowork,
  ...stubRegisteredBots,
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
  setBotsMemory: async () => {},
  previewIsolationOff: async () => ({ outcome: SwitchOutcome.SwitchReady }),
  turnIsolationOff: async () => ({ outcome: SwitchOutcome.Switched }),
  turnIsolationOn: async () => ({ outcome: SwitchOutcome.Switched }),
  setDeveloperMode: async () => ({
    outcome: DeveloperOutcome.DeveloperChanged,
    detail: "",
  }),
  onOpenBot: () => () => {},
  onAccessNotice: () => () => {},
  onRegistrationEnded: () => () => {},
  accessTrouble: async () => [],
  onOpenChat: () => () => {},
  onLinkOpened: () => () => {},
  onWalk: () => () => {},
  takeLink: async () => null,
  copy: async () => {},
  stop: async () => ({ afterCurrentUnsupported: false }),
  start: async () => ({ notReconnected: false }),
  restart: async () => {},
  deleteBot: async () => ({
    deleted: true,
    afterCurrentUnsupported: false,
    trashUnavailable: false,
    left: DeleteStep.$zero,
    mounted: false,
    kept: { keptBy: "", botRemoved: false },
  }),
  openBotFolders: async () => {},
  leftFolders: async () => [],
  checkDelete: async () => ({
    tooOld: false,
    trashUnavailable: false,
    mounted: false,
  }),
  leftFolderSize: async () => 0,
  removeLeftFolders: async () => ({
    trashUnavailable: false,
    mounted: false,
  }),
  memory: async () => ({
    state: MemoryState.MemoryRead,
    lines: [],
    files: [],
  }),
  forgetMemory: async () => ({ state: MemoryState.MemoryDone }),
  screenTargets: async () => [],
  takeOver: async () => {},
  handBack: async () => {},
  screenInput: async () => {},
  clearProfile: async () => {},
  screenActivity: async () => [],
  stopScreens: async () => {},
  watchScreen: async () => () => {},
  openLink: () => {},
  ...over,
});

import type { Word } from "./messages.en";
import {
  BotStatusService,
  IsolationState,
  ParticipantService,
} from "../bindings/github.com/garamsh/garam/garam-desktop/internal/app";
import {
  type DefaultChange,
  Kind,
  type KindStatus,
  WorkspaceKind,
} from "../bindings/github.com/garamsh/garam/garam-desktop/internal/participant";
import * as place from "../bindings/github.com/garamsh/garam/garam-desktop/internal/place";

export { IsolationState, WorkspaceKind };
export { Gap } from "../bindings/github.com/garamsh/garam/garam-desktop/internal/place";
export type { DefaultChange, KindStatus };

// Where a kind of workspace is named, in the words a person reads.
export const KIND_WORDS: Record<string, Word> = {
  [WorkspaceKind.KindHostSandbox]: "workspace.hostSandbox",
  [WorkspaceKind.KindContainer]: "workspace.container",
  [WorkspaceKind.KindMvmd]: "workspace.mvmd",
};

// What the page asks of the core about where bots work, through the
// bindings generated from the core's bound services.
export const workspaceCore = {
  // Every kind of workspace, each with whether this PC can run it.
  workspaceKinds: async () => (await ParticipantService.WorkspaceKinds()) ?? [],
  // Where a bot that names no kind works.
  workspaceDefault: async () => await ParticipantService.WorkspaceDefault(),
  // The bots that would restart if the default became kind. Changes
  // nothing.
  previewWorkspaceDefault: async (kind: WorkspaceKind) =>
    await ParticipantService.PreviewWorkspaceDefault(kind),
  // Keeps the default and has the bots that follow it work there, each
  // after its current task.
  setWorkspaceDefault: async (kind: WorkspaceKind) =>
    await ParticipantService.SetWorkspaceDefault(kind),
  // Has the bot work in kind after its current task; no kind has it
  // follow the default.
  setWorkspaceKind: async (bot: string, kind: WorkspaceKind) =>
    await ParticipantService.SetWorkspaceKind(bot, kind),
  // How far the bot's workspace is held apart from the PC's others.
  botIsolation: async (bot: string) => await BotStatusService.Isolation(bot),
  // How many organizations' material the bot has handled.
  botMixed: async (bot: string) => await BotStatusService.Mixed(bot),
};

// A PC that can run every kind and holds the host sandbox as its
// default, for a test to override.
export const stubWorkspace: typeof workspaceCore = {
  workspaceKinds: async () => [
    { kind: WorkspaceKind.KindHostSandbox, ready: true, message: "" },
    { kind: WorkspaceKind.KindContainer, ready: true, message: "" },
    { kind: WorkspaceKind.KindMvmd, ready: true, message: "" },
  ],
  workspaceDefault: async () => WorkspaceKind.KindHostSandbox,
  previewWorkspaceDefault: async (kind) => ({ kind, restarts: [] }),
  setWorkspaceDefault: async (kind) => ({ kind, restarts: [] }),
  setWorkspaceKind: async (bot, kind) => ({
    id: bot,
    kind: Kind.KindBot,
    name: bot,
    role: "",
    soul: "",
    look: "",
    workspaceKind: kind,
  }),
  // An unread daemon: the stand-in claims nothing it cannot prove.
  botIsolation: async () => ({
    state: IsolationState.IsolationUnknown,
    isolation: {
      kind: place.WorkspaceKind.KindHostSandbox,
      isolated: false,
      ownWorkspaceOnly: false,
      gaps: [place.Gap.GapSharedKernel, place.Gap.GapUnknown],
    },
  }),
  botMixed: async () => ({ count: 0, mixed: false }),
};

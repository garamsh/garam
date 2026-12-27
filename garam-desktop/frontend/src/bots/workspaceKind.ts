import type { Word } from "../messages.en";
import {
  BotStatusService,
  IsolationState,
  ParticipantService,
} from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/app";
import {
  type DefaultChange,
  Kind,
  type KindStatus,
  WorkspaceKind,
} from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/participant";
import * as place from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/place";

export { IsolationState, WorkspaceKind };
export { Gap } from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/place";
export type { DefaultChange, KindStatus };

// Where a kind of workspace is named, in the words a person reads.
export const KIND_WORDS: Record<string, Word> = {
  [WorkspaceKind.KindHostSandbox]: "workspace.hostSandbox",
};

// Whether a bot of kind works in a workspace of its own, apart from the
// PC's files: every kind but the host sandbox, which runs on the PC. A
// kind not known yet is not.
export const worksApart = (kind: WorkspaceKind | undefined): boolean =>
  kind !== undefined &&
  kind !== WorkspaceKind.$zero &&
  kind !== WorkspaceKind.KindHostSandbox;

// The name a person reads for a kind: its words where the app has
// them, else the kind's own name, as a newer daemon may list a kind
// this page was built before.
export const kindName = (t: (word: Word) => string, kind: string): string => {
  const word = KIND_WORDS[kind];
  return word === undefined ? kind : t(word);
};

// The kinds a person may choose among: those this PC lists, or every
// kind the page knows where it lists none. While only one is, there is
// nothing to choose and no choice is shown.
export const offeredKinds = (statuses: KindStatus[]): WorkspaceKind[] =>
  statuses.length > 0
    ? statuses.map((status) => status.kind)
    : Object.values(WorkspaceKind).filter(
        (kind) => kind !== WorkspaceKind.$zero,
      );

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

// A PC that can run its one kind and holds the host sandbox as its
// default, for a test to override.
export const stubWorkspace: typeof workspaceCore = {
  workspaceKinds: async () => [
    { kind: WorkspaceKind.KindHostSandbox, ready: true, message: "" },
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

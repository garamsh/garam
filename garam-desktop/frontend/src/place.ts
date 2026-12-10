import { Browser, Call, Clipboard, Events } from "@wailsio/runtime";

import { accountCore } from "./account";
import { hubCore } from "./hub";

// The task a Bot has in hand.
export interface CurrentTask {
  summary: string;
  startedAt: string;
}

export interface FinishedTask {
  summary: string;
  finishedAt: string;
  outcome: "done" | "failed" | "cancelled" | "unknown";
  links?: { url: string; title?: string }[];
}

// Whether a Bot can take a message. The reason is an open enumeration.
export interface Availability {
  status: "True" | "False" | "Unknown";
  reason: string;
  since: string;
}

// One Bot of the place, as the core's PlaceService lists it.
export interface Bot {
  name: string;
  role: string;
  stopped: boolean;
  // A stop after the current task is pending.
  stopping: boolean;
  activity: { current?: CurrentTask; finished: FinishedTask[] };
  // Absent where the daemon has written no condition.
  available?: Availability;
  // What needs the person, which the core reads; "" where nothing does.
  fault: "" | "unresponsive" | "failed";
}

// The place's Bots, or why there is no list of them, with the core's
// error as detail.
export type Listing =
  | { state: "read"; bots: Bot[] }
  | { state: "down"; detail: string }
  // user is the account to admit to the daemon.
  | { state: "notAdmitted"; detail: string; user: string }
  // daemonOlder says the daemon, not the app, is behind.
  | { state: "unsupported"; detail: string; daemonOlder: boolean };

// What asking for the daemon's start came to.
export interface DaemonStart {
  outcome: "started" | "noPkexec" | "refused" | "failed";
  detail: string;
}

// What asking for this account's admission to the daemon came to.
export interface DaemonAdmit {
  outcome: "admitted" | "noPkexec" | "refused" | "failed";
  detail: string;
}

// When a stop takes effect.
export type StopMode = "after-current" | "now";

export interface StopAnswer {
  // The daemon is too old to wait for the current task: nothing was
  // stopped.
  afterCurrentUnsupported: boolean;
}

// The core's bound service, named by its package path and type.
const PLACE =
  "github.com/garamsh/garam/garam-desktop/internal/app.PlaceService";
const DAEMON =
  "github.com/garamsh/garam/garam-desktop/internal/app.DaemonService";

// The event the core sends when a notification is clicked, which
// cmd/garam-desktop spells too.
const OPEN_BOT = "open-bot";

// What the page asks of the core. The page holds no socket and no
// token: the core reaches the daemon.
export const core = {
  ...accountCore,
  ...hubCore,
  listBots: async () => (await Call.ByName(`${PLACE}.Bots`)) as Listing,
  startService: async () =>
    (await Call.ByName(`${DAEMON}.Start`)) as DaemonStart,
  admit: async () => (await Call.ByName(`${DAEMON}.Admit`)) as DaemonAdmit,
  // Calls open with the Bot a clicked notification names, and answers
  // what ends that.
  onOpenBot: (open: (name: string) => void) =>
    Events.On(OPEN_BOT, (event) => open(event.data as string)),
  copy: (text: string) => Clipboard.SetText(text),
  stop: async (name: string, mode: StopMode) =>
    (await Call.ByName(`${PLACE}.Stop`, name, mode)) as StopAnswer,
  start: async (name: string) => {
    await Call.ByName(`${PLACE}.Start`, name);
  },
  restart: async (name: string) => {
    await Call.ByName(`${PLACE}.Restart`, name);
  },
  // Opens a link in the system's browser, never in the app's window.
  openLink: (url: string) => void Browser.OpenURL(url),
};

export type Core = typeof core;

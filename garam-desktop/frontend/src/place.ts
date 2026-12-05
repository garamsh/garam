import { Browser, Call } from "@wailsio/runtime";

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

// What the page asks of the core. The page holds no socket and no
// token: the core reaches the daemon.
export const core = {
  listBots: async () => (await Call.ByName(`${PLACE}.Bots`)) as Bot[],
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

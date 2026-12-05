import { Call } from "@wailsio/runtime";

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

// The core's bound method, named by its package path, type and method.
const BOTS =
  "github.com/garamsh/garam/garam-desktop/internal/app.PlaceService.Bots";

// listBots asks the core for the place's Bots. The page holds no
// socket and no token: the core reaches the daemon.
export async function listBots(): Promise<Bot[]> {
  return (await Call.ByName(BOTS)) as Bot[];
}

import { Call } from "@wailsio/runtime";

// One Bot of the place, as the core's PlaceService lists it.
export interface Bot {
  name: string;
  role: string;
  stopped: boolean;
}

// The core's bound method, named by its package path, type and method.
const BOTS =
  "github.com/garamsh/garam/garam-desktop/internal/app.PlaceService.Bots";

// listBots asks the core for the place's Bots. The page holds no
// socket and no token: the core reaches the daemon.
export async function listBots(): Promise<Bot[]> {
  return (await Call.ByName(BOTS)) as Bot[];
}

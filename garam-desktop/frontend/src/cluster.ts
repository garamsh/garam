import { ClusterService } from "../bindings/github.com/garamsh/garam/garam-desktop/internal/app";
import type * as account from "../bindings/github.com/garamsh/garam/garam-desktop/internal/account";
import type * as app from "../bindings/github.com/garamsh/garam/garam-desktop/internal/app";

// The types of what the cluster takes and answers are generated from
// the core's Go types (make -C garam-desktop gen); these are the page's
// names for them.
export type ClusterBot = account.ClusterBot;
export type Placed = app.Placed;

// What the page asks of the core about the person's own instance of the
// default cluster. The core holds the session; the page names a bot.
export const clusterCore = {
  // The bots the person placed there.
  clusterBots: async () => (await ClusterService.Bots()) ?? [],
  // Sends the bot of this PC to the cluster, or its next generation;
  // answers what stayed behind.
  placeOnCluster: async (name: string) => await ClusterService.Place(name),
  // Takes the bot off the cluster. The bot of this PC stays.
  removeFromCluster: async (name: string) => {
    await ClusterService.Remove(name);
  },
};

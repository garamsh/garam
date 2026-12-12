import type { Core } from "./place";

// No bot on the default cluster, for a test to override.
export const stubCluster: Pick<
  Core,
  "clusters" | "clusterBots" | "placeOnCluster" | "removeFromCluster"
> = {
  clusters: async () => [],
  clusterBots: async () => [],
  placeOnCluster: async (name) => ({
    bot: { name, generation: 1 },
    notHosted: [],
  }),
  removeFromCluster: async () => {},
};

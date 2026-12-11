import { Origin } from "../bindings/github.com/garamsh/garam/bot/api/daemon/v1alpha1";
import { Lifetime } from "../bindings/github.com/garamsh/garam/bot/api/declaration/v1alpha1";
import type { BotSettings, Core } from "./place";

// The place's own Bot on Claude Code, for a test to override.
export const botSettings = (
  harness = "claude-code",
  over: Partial<BotSettings> = {},
): BotSettings => ({
  name: "reviewer",
  owner: "cluster",
  origin: Origin.OriginAPI,
  revision: "1",
  stopped: false,
  stopping: false,
  settings: {
    definition: { role: "Reviews pull requests", instructions: "", harness },
    environment: {
      internet: ["api.anthropic.com"],
      files: Lifetime.LifetimeBot,
      size: "standard",
      image: "",
      runtime: "",
    },
  },
  ...over,
});

export const stubSettings: Pick<Core, "readBot" | "updateBot"> = {
  readBot: async () => botSettings(),
  updateBot: async () => ({ afterCurrentUnsupported: false }),
};

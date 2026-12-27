import { modelLabel } from "@garam/design/lib/models";
import { useCallback, useMemo, useState } from "react";

import { useDaemonRead } from "../lib/useDaemonRead";
import { useT } from "../i18n";
import type { Core, Engine } from "../core/place";

// What a bot runs on: an engine by its catalog ID, whose models the
// engine runs, and the model. Empty is what is not known, and for the
// model the engine's own.
export type BotAI = {
  engine: string;
  company?: string;
  model?: string;
};

// The AI a bot of this PC declares to the place.
export const declaredAI = (bot: { harness: string; model: string }): BotAI => ({
  engine: bot.harness,
  model: bot.model,
});

// useAIWords says an AI as its model (ADR-0412): "Claude Opus 5.5", and
// the engine's own where no model is set, by the name the catalog gives
// the engine. A column headed AI names the engine alone.
export function useAIWords(core: Pick<Core, "engines">) {
  const t = useT();
  const [catalog, setCatalog] = useState<Engine[]>();
  const read = useCallback(
    (current: () => boolean) =>
      core.engines().then(
        (list) => {
          if (current()) setCatalog(list);
        },
        // The bot is said by its engine's ID where the names are not
        // read.
        () => {
          if (current()) setCatalog([]);
          return false;
        },
      ),
    [core],
  );
  useDaemonRead(read);
  return useMemo(
    () => (ai: BotAI | null | undefined, column?: "column") => {
      if (!ai?.engine) return t("ai.unknown");
      if (ai.model) return modelLabel(ai.model).name;
      // Until the catalog answers nothing is said, so that no engine
      // shows by its ID for a moment.
      if (!catalog) return "";
      const engine = catalog.find((one) => one.id === ai.engine);
      const name = engine?.name ?? ai.engine;
      return column ? name : t("model.engineOwn", { engine: name });
    },
    [catalog, t],
  );
}

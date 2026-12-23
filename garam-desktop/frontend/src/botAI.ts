import { modelLabel } from "@garam/design/lib/models";
import { useEffect, useMemo, useState } from "react";

import { useT } from "./i18n";
import type { Bot, Core, Engine } from "./place";
import { type Registration, RegistrationState } from "./registeredBots";

// What a bot runs on: an engine by its catalog ID, whose models the
// engine runs, and the model. Empty is what is not known, and for the
// model the engine's own. declared is what this PC knows of itself; the
// rest garam answered.
export type BotAI = {
  engine: string;
  company?: string;
  model?: string;
  declared?: true;
};

// The AI a bot of this PC declares to the place.
export const declaredAI = (bot: { harness: string; model: string }): BotAI => ({
  engine: bot.harness,
  model: bot.model,
  declared: true,
});

// useAIWords says an AI as its company and its model (ADR-0394 decision
// 19): "Anthropic · Claude Opus 5.5". The catalog gives the company of
// what this PC declares. One garam answered without a company says it is
// not known, since garam leaves out a company its model route hides.
export function useAIWords(core: Pick<Core, "engines">) {
  const t = useT();
  const [catalog, setCatalog] = useState<Engine[]>();
  useEffect(() => {
    let live = true;
    core.engines().then(
      (list) => live && setCatalog(list),
      // The bot is said by its engine's ID where the names are not
      // read.
      () => live && setCatalog([]),
    );
    return () => {
      live = false;
    };
  }, [core]);
  return useMemo(
    () => (ai: BotAI | null | undefined) => {
      if (!ai?.engine) return t("ai.unknown");
      // Until the catalog answers nothing is said, so no company shows
      // as not known for a moment.
      if (!catalog) return "";
      const engine = catalog.find((one) => one.id === ai.engine);
      const name = engine?.name ?? ai.engine;
      const company =
        ai.company ||
        (ai.declared && engine?.company) ||
        t("ai.companyUnknown", { engine: name });
      const model = ai.model
        ? modelLabel(ai.model).name
        : t("model.engineOwn", { engine: name });
      return `${company} · ${model}`;
    },
    [catalog, t],
  );
}

// tellingOf is what the organization of the bot's registration was told
// of its AI: undefined where no organization holds the bot, and at only
// where it was told what the bot runs on now.
export function tellingOf(
  bot: Pick<Bot, "name" | "harness" | "model">,
  registrations: Registration[],
): { at?: string } | undefined {
  const one = registrations.find(
    (each) =>
      each.bot === bot.name && each.state === RegistrationState.StateActive,
  );
  if (!one || !bot.harness) return undefined;
  return one.ai.engine === bot.harness && one.ai.model === bot.model
    ? { at: one.aiToldAt }
    : {};
}

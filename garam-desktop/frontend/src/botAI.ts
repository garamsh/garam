import { useEffect, useMemo, useState } from "react";

import { useT } from "./i18n";
import type { Core, Engine } from "./place";
import { type Registration, RegistrationState } from "./registeredBots";

// What a bot runs on: an engine by its catalog ID, whose models the
// engine runs, and the model. Empty is what is not known, and for the
// model the engine's own.
export type BotAI = { engine: string; company?: string; model?: string };

// The AI a bot of this PC declares to the place.
export const declaredAI = (bot: { harness: string; model: string }): BotAI => ({
  engine: bot.harness,
  model: bot.model,
});

// useAIWords says an AI as its company and its model (ADR-0394 decision
// 19): "Anthropic · Claude Opus 5.5". A company comes from what garam
// answered or from the catalog, and is said to be not known where
// neither has one.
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
        engine?.company ||
        t("ai.companyUnknown", { engine: name });
      const model = ai.model
        ? (engine?.models?.find((one) => one.id === ai.model)?.name ?? ai.model)
        : t("model.engineOwn", { engine: name });
      return `${company} · ${model}`;
    },
    [catalog, t],
  );
}

// toldAt is when the organization of the bot's registration was told
// what the bot runs on now, undefined where it was not.
export function toldAt(
  bot: { name: string; harness: string; model: string },
  registrations: Registration[],
): string | undefined {
  const one = registrations.find(
    (each) =>
      each.bot === bot.name && each.state === RegistrationState.StateActive,
  );
  return one &&
    one.ai.engine !== "" &&
    one.ai.engine === bot.harness &&
    one.ai.model === bot.model
    ? one.aiToldAt
    : undefined;
}

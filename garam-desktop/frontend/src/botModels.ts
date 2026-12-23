import type { ModelPickerWords } from "@garam/design/components/model-picker";
import { useMemo } from "react";

import { type Secret, SecretKind, SecretProvider } from "./hub";
import { useT } from "./i18n";
import type { Engine } from "./place";

// The provider whose model key each engine's bot reaches its model with.
const KEY_PROVIDERS: Record<string, SecretProvider> = {
  "claude-code": SecretProvider.ProviderAnthropic,
  codex: SecretProvider.ProviderOpenAI,
};

// The model key a bot on engine was given, the first listed.
export const modelKey = (
  engine: string | undefined,
  secrets: Secret[],
  bot?: string,
) =>
  secrets.find(
    (each) =>
      each.kind === SecretKind.KindModel &&
      each.provider === (engine && KEY_PROVIDERS[engine]) &&
      (each.uses ?? []).some((use) => use.bot === bot),
  );

// The models a bot on engine may be given: the engine's, and for a bot
// given a model key, those of them the key allows, as the gateway
// refuses the rest. The first key listed is the bot's (bot ADR-0096).
// named is that a model has to be chosen: the engine's own may be one
// the key refuses.
export function botModels(
  engine: Engine | undefined,
  secrets: Secret[] = [],
  bot?: string,
): { ids: string[]; named: boolean } {
  const ids = engine?.models?.map((each) => each.id) ?? [];
  const key = modelKey(engine?.id, secrets, bot);
  if (!key || ids.length === 0) return { ids, named: false };
  const allowed = key.allowedModels ?? [];
  return { ids: ids.filter((id) => allowed.includes(id)), named: true };
}

export function useModelWords(): ModelPickerWords {
  const t = useT();
  return useMemo(
    () => ({
      choose: t("model.choose"),
      search: t("model.search"),
      none: t("model.none"),
      recommended: t("model.recommended"),
      other: t("model.other"),
      gone: (model: string) => t("model.gone", { model }),
    }),
    [t],
  );
}

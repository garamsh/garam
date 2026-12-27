import type { ModelPickerWords } from "@garam/design/components/model-picker";
import { isFree } from "@garam/design/lib/models";
import { useMemo } from "react";

import { type Secret, SecretKind, SecretProvider } from "../core/hub";
import { useT } from "../i18n";
import { type Engine, SignInKind } from "../core/place";

// The providers whose model keys each engine's bot reaches its model
// with. opencode's model names which, as provider/model.
const KEY_PROVIDERS: Record<string, SecretProvider[]> = {
  "claude-code": [
    SecretProvider.ProviderAnthropic,
    SecretProvider.ProviderFoundry,
  ],
  codex: [SecretProvider.ProviderOpenAI],
  opencode: [SecretProvider.ProviderAnthropic, SecretProvider.ProviderOpenAI],
};

// Whether secret is a model key of the bot's that its engine takes.
const isKeyOf = (
  engine: string | undefined,
  secret: Secret,
  bot: string | undefined,
) =>
  secret.kind === SecretKind.KindModel &&
  !!engine &&
  !!KEY_PROVIDERS[engine]?.some((one) => one === secret.provider) &&
  (secret.uses ?? []).some((use) => use.bot === bot);

// The model key a bot on engine was given, the first listed.
export const modelKey = (
  engine: string | undefined,
  secrets: Secret[],
  bot?: string,
) => secrets.find((each) => isKeyOf(engine, each, bot));

// The models a bot on engine may be given: the engine's, and for a bot
// given a model key, those of them the key allows, as the gateway
// refuses the rest. The first key listed is the bot's (bot ADR-0096).
// named is that a model has to be chosen: the engine's own may be one
// the key refuses, and an engine that runs on a key alone has none.
// Such a one takes a key of each provider, the first listed of each, and
// its free models need none.
export function botModels(
  engine: Engine | undefined,
  secrets: Secret[] = [],
  bot?: string,
): { ids: string[]; named: boolean } {
  const ids = engine?.models?.map((each) => each.id) ?? [];
  if (engine?.signIn.kind === SignInKind.SignInKey) {
    const keys = (KEY_PROVIDERS[engine.id] ?? []).flatMap((provider) => {
      const key = secrets.find(
        (each) => each.provider === provider && isKeyOf(engine.id, each, bot),
      );
      return key ? [key] : [];
    });
    const allowed = keys.flatMap((key) =>
      (key.allowedModels ?? []).map((model) => `${key.provider}/${model}`),
    );
    return {
      ids: keys.length ? [...allowed, ...ids.filter(isFree)] : ids,
      named: true,
    };
  }
  const key = modelKey(engine?.id, secrets, bot);
  if (!key || ids.length === 0) return { ids, named: false };
  const allowed = key.allowedModels ?? [];
  return {
    ids: ids.filter((id) => allowed.includes(id)),
    // A bot runs the resource's first deployment where its own model is
    // none of them (bot ADR 0137).
    named: key.provider !== SecretProvider.ProviderFoundry,
  };
}

// Those of ids a bot may use beside other, its model or its tasks': a
// bot reaches either the free models or those of its key. An empty other
// is the same model as this one.
export const usableWith = (ids: string[], other: string) =>
  other ? ids.filter((id) => isFree(id) === isFree(other)) : ids;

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

import type { ModelPickerWords } from "@garam/design/components/model-picker";
import { isFree } from "@garam/design/lib/models";
import { useMemo } from "react";

import { type Secret, SecretKind, SecretProvider } from "../core/hub";
import { useT } from "../i18n";
import { type Engine, SignInKind } from "../core/place";

// The clouds Claude Code's settings name, whose keys are read there (bot
// ADR 0137).
const CLOUD_PROVIDERS = [
  SecretProvider.ProviderFoundry,
  SecretProvider.ProviderBedrock,
  SecretProvider.ProviderVertex,
];

export const isCloud = (provider: SecretProvider | undefined) =>
  !!provider && CLOUD_PROVIDERS.includes(provider);

// Whether the gateway counts the tokens of a key of this provider.
export const countsTokens = (provider: SecretProvider | undefined) =>
  provider !== SecretProvider.ProviderBedrock &&
  provider !== SecretProvider.ProviderVertex;

// The providers whose model keys each engine's bot reaches its model
// with. opencode's model names which, as provider/model.
const KEY_PROVIDERS: Record<string, SecretProvider[]> = {
  "claude-code": [SecretProvider.ProviderAnthropic, ...CLOUD_PROVIDERS],
  codex: [SecretProvider.ProviderOpenAI],
  opencode: [SecretProvider.ProviderAnthropic, SecretProvider.ProviderOpenAI],
};

// The model keys a bot on engine can run on, held or not.
export const keysFor = (engine: string | undefined, secrets: Secret[]) =>
  secrets.filter(
    (each) =>
      each.kind === SecretKind.KindModel &&
      !!engine &&
      !!KEY_PROVIDERS[engine]?.some((one) => one === each.provider),
  );

// The keys of those a bot was given, in the order listed.
export const keysOf = (
  engine: string | undefined,
  secrets: Secret[],
  bot: string,
) =>
  keysFor(engine, secrets).filter((each) =>
    (each.uses ?? []).some((use) => use.bot === bot),
  );

// The model key a bot on engine was given, the first listed.
export const modelKey = (
  engine: string | undefined,
  secrets: Secret[],
  bot?: string,
) => (bot === undefined ? undefined : keysOf(engine, secrets, bot)[0]);

// The models a bot on engine may be given: the engine's, and for a bot
// that holds model keys, those of them the key allows, as the gateway
// refuses the rest. The first key listed is the bot's (bot ADR-0096).
// named is that a model has to be chosen: the engine's own may be one
// the key refuses, and an engine that runs on a key alone has none.
// Such a one takes a key of each provider, the first listed of each, and
// its free models need none: with no key, those are all it may be
// given.
export function modelsOn(
  engine: Engine | undefined,
  held: Secret[],
): { ids: string[]; named: boolean } {
  const ids = engine?.models?.map((each) => each.id) ?? [];
  if (engine?.signIn.kind === SignInKind.SignInKey) {
    const keys = (KEY_PROVIDERS[engine.id] ?? []).flatMap((provider) => {
      const key = held.find((each) => each.provider === provider);
      return key ? [key] : [];
    });
    const allowed = keys.flatMap((key) =>
      (key.allowedModels ?? []).map((model) => `${key.provider}/${model}`),
    );
    return { ids: [...allowed, ...ids.filter(isFree)], named: true };
  }
  // A key of the bot's own comes before a cloud's.
  const key = held.find((each) => !isCloud(each.provider)) ?? held[0];
  const allowed = key?.allowedModels ?? [];
  if (!key || allowed.length === 0) return { ids, named: false };
  const listed = ids.filter((id) => allowed.includes(id));
  // A bot runs the first of the cloud's models where its own is none of
  // them (bot ADR 0137).
  if (isCloud(key.provider)) {
    return { ids: listed, named: false };
  }
  // A key may allow a model the catalog does not list.
  const others = allowed.filter((id) => !ids.includes(id));
  return { ids: [...listed, ...others], named: true };
}

// The models of the keys bot holds, as modelsOn answers them.
export const botModels = (
  engine: Engine | undefined,
  secrets: Secret[] = [],
  bot?: string,
) =>
  modelsOn(engine, bot === undefined ? [] : keysOf(engine?.id, secrets, bot));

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

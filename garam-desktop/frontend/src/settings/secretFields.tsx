import { engineModels, modelLabel } from "@garam/design/lib/models";
import { Input } from "@garam/design/ui/input";
import { Textarea } from "@garam/design/ui/textarea";
import { useState } from "react";

import { type SecretAnswer, SecretProvider, SecretState } from "../core/hub";
import { isCloud } from "../bots/botModels";
import { useT } from "../i18n";
import { message } from "../lib/message";

// The select the forms of this screen share.
export const SELECT =
  "h-9 rounded-md border bg-background px-2 text-sm font-normal";

// What the owner does about a step a secret's answer did not take.
export const unanswered = (
  t: ReturnType<typeof useT>,
  answer: SecretAnswer,
) => {
  switch (answer.state) {
    case SecretState.SecretNoKeyring:
      return t("secrets.noKeyring");
    case SecretState.SecretKeyringLocked:
      return t("secrets.locked");
    case SecretState.SecretKeyringRefused:
      return t("secrets.refused", { detail: answer.detail });
    case SecretState.SecretGatewayRefused:
      return t("secrets.gatewayRefused", { detail: message(answer.detail, t) });
    case SecretState.SecretDone:
      return "";
    default:
      // Go's zero value, which the core never answers.
      return answer.state satisfies SecretState.$zero;
  }
};

// The sites typed in the field, one to a line or apart by commas. The
// core says which of them are no site.
export const sitesOf = (text: string) => text.split(/[\s,]+/).filter(Boolean);

// The models typed in the field, one to a line.
export const modelsOf = (text: string) =>
  text
    .split("\n")
    .map((line) => line.trim())
    .filter(Boolean);

// A limit typed in a field: none is 0, which the core keeps as no
// limit. NaN is no number, which the core is not asked.
export const limitOf = (text: string) =>
  text.trim() === "" ? 0 : Number(text);
export const validLimit = (text: string) => {
  const n = limitOf(text);
  return Number.isInteger(n) && n >= 0;
};

export function SitesField({
  value,
  onChange,
}: {
  value: string;
  onChange: (value: string) => void;
}) {
  const t = useT();
  return (
    <label className="flex flex-col gap-1.5 text-sm font-medium">
      {t("secrets.sites")}
      <Textarea
        value={value}
        onChange={(event) => onChange(event.target.value)}
        placeholder={"api.example.com\n*.example.com"}
        spellCheck={false}
        className="font-mono font-normal"
      />
    </label>
  );
}

// The models a key allows: an Anthropic key's are ticked among those
// garam knows Claude Code to run, with any the key already holds. garam
// knows no list of another provider's, so those are written.
function AllowedModels({
  provider,
  models,
  setModels,
}: {
  provider: SecretProvider | undefined;
  models: string;
  setModels: (value: string) => void;
}) {
  const t = useT();
  // What the key held when the form opened stays listed once unticked.
  const [held] = useState(() => modelsOf(models));
  if (provider !== SecretProvider.ProviderAnthropic) {
    return (
      <label className="flex flex-col gap-1.5 text-sm font-medium">
        {t("secrets.modelsField")}
        <Textarea
          value={models}
          onChange={(event) => setModels(event.target.value)}
          spellCheck={false}
          className="font-mono font-normal"
        />
      </label>
    );
  }
  const chosen = modelsOf(models);
  const listed = [...new Set([...engineModels("claude-code"), ...held])];
  return (
    <fieldset className="flex flex-col gap-1.5 text-sm">
      <legend className="mb-1.5 font-medium">{t("secrets.modelsPick")}</legend>
      {listed.map((id) => (
        <label key={id} className="flex items-center gap-2">
          <input
            type="checkbox"
            checked={chosen.includes(id)}
            onChange={(event) =>
              setModels(
                listed
                  .filter((each) =>
                    each === id ? event.target.checked : chosen.includes(each),
                  )
                  .join("\n"),
              )
            }
            className="size-4 accent-primary"
          />
          {modelLabel(id).name}
        </label>
      ))}
    </fieldset>
  );
}

// The fields of a model key's own options: the models it allows and its
// limit of a day, which is optional.
export function ModelOptions({
  provider,
  models,
  setModels,
  tokens,
  setTokens,
}: {
  provider: SecretProvider | undefined;
  models: string;
  setModels: (value: string) => void;
  tokens: string;
  setTokens: (value: string) => void;
}) {
  const t = useT();
  return (
    <>
      {/* A cloud's are what Claude Code's settings name. */}
      {!isCloud(provider) && (
        <AllowedModels
          provider={provider}
          models={models}
          setModels={setModels}
        />
      )}
      <label className="flex flex-col gap-1.5 text-sm font-medium">
        {t("secrets.tokensField")}
        <Input
          inputMode="numeric"
          value={tokens}
          onChange={(event) => setTokens(event.target.value)}
          className="font-normal"
        />
      </label>
    </>
  );
}

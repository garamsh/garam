import { useBusyHands } from "@garam/design/hooks/use-handed";
import { Button } from "@garam/design/ui/button";
import { Input } from "@garam/design/ui/input";
import { useUnsaved } from "@garam/design/settings/unsaved";
import { useState } from "react";

import {
  type HubCore,
  SecretKind,
  SecretProvider,
  SecretState,
} from "../core/hub";
import { useT } from "../i18n";
import { message } from "../lib/message";
import { SiteAsk, useSiteAsk } from "../inbox/SiteAddress";
import {
  SELECT,
  unanswered,
  sitesOf,
  modelsOf,
  limitOf,
  validLimit,
  SitesField,
  ModelOptions,
} from "./secretFields";

export function NewSecretForm({
  core,
  added,
  cancel,
}: {
  core: HubCore;
  added: () => void;
  cancel: () => void;
}) {
  const t = useT();
  const [name, setName] = useState("");
  // Held only until the secret is kept, which closes the form.
  const [value, setValue] = useState("");
  const [kind, setKind] = useState(SecretKind.KindModel);
  const [provider, setProvider] = useState(SecretProvider.ProviderAnthropic);
  const [sites, setSites] = useState("");
  const [models, setModels] = useState("");
  const [tokens, setTokens] = useState("");
  // A secret is given to no other window.
  useBusyHands(!!(name || value));
  const [busy, setBusy] = useState(false);
  const [failure, setFailure] = useState<string>();
  useUnsaved(name !== "" || value !== "");
  const ask = useSiteAsk(core);
  const complete =
    name.trim() !== "" &&
    value !== "" &&
    (kind !== SecretKind.KindHTTP || !!sitesOf(sites).length) &&
    (kind !== SecretKind.KindModel || validLimit(tokens));

  const submit = async (event: React.FormEvent) => {
    event.preventDefault();
    if (!complete) return;
    setBusy(true);
    setFailure(undefined);
    const model = kind === SecretKind.KindModel;
    if (
      kind === SecretKind.KindHTTP &&
      !ask.asked &&
      (await ask.check(sitesOf(sites)))
    )
      return setBusy(false);
    core
      .addSecret({
        name,
        value,
        kind,
        provider: model ? provider : undefined,
        allowedModels: model ? modelsOf(models) : [],
        limits: { tokensPerDay: model ? limitOf(tokens) : 0 },
        sites: kind === SecretKind.KindHTTP ? sitesOf(sites) : [],
      })
      .then(
        async (answer) => {
          // A secret the gateway did not take is kept in the keyring
          // all the same, and the core tries the gateway again at its
          // next start, so it is added.
          if (
            answer.state === SecretState.SecretDone ||
            answer.state === SecretState.SecretGatewayRefused
          ) {
            // One not kept is asked for again in the Inbox.
            await ask.confirm().catch(() => {});
            return added();
          }
          setFailure(unanswered(t, answer));
          setBusy(false);
        },
        (error) => {
          setFailure(t("secrets.addFailed", { reason: message(error) }));
          setBusy(false);
        },
      );
  };

  return (
    <form
      onSubmit={submit}
      aria-label={t("secrets.new")}
      className="rounded-xl border bg-card p-4"
    >
      <fieldset disabled={busy} className="flex flex-col gap-4">
        <label className="flex flex-col gap-1.5 text-sm font-medium">
          {t("secrets.kind")}
          <select
            value={kind}
            onChange={(event) => setKind(event.target.value as SecretKind)}
            className={SELECT}
          >
            <option value={SecretKind.KindModel}>
              {t("secrets.kind.model")}
            </option>
            <option value={SecretKind.KindHTTP}>
              {t("secrets.kind.http")}
            </option>
          </select>
        </label>
        <label className="flex flex-col gap-1.5 text-sm font-medium">
          {t("secrets.name")}
          <Input
            value={name}
            onChange={(event) => setName(event.target.value)}
            className="font-normal"
          />
        </label>
        <label className="flex flex-col gap-1.5 text-sm font-medium">
          {t("secrets.value")}
          <Input
            type="password"
            autoComplete="new-password"
            value={value}
            onChange={(event) => setValue(event.target.value)}
            className="font-normal"
          />
        </label>
        {kind === SecretKind.KindHTTP && (
          <SitesField
            value={sites}
            onChange={(text) => {
              setSites(text);
              ask.clear();
            }}
          />
        )}
        {kind === SecretKind.KindHTTP && ask.asked && (
          <SiteAsk asked={ask.asked} />
        )}
        {kind === SecretKind.KindModel && (
          <>
            <label className="flex flex-col gap-1.5 text-sm font-medium">
              {t("secrets.provider")}
              <select
                value={provider}
                onChange={(event) => {
                  setProvider(event.target.value as SecretProvider);
                  // A model is one provider's name.
                  setModels("");
                }}
                className={SELECT}
              >
                <option value={SecretProvider.ProviderAnthropic}>
                  {t("secrets.provider.anthropic")}
                </option>
                <option value={SecretProvider.ProviderOpenAI}>
                  {t("secrets.provider.openai")}
                </option>
              </select>
            </label>
            <ModelOptions
              key={provider}
              provider={provider}
              models={models}
              setModels={setModels}
              tokens={tokens}
              setTokens={setTokens}
            />
          </>
        )}
        {failure && (
          <p role="alert" className="text-xs text-danger">
            {failure}
          </p>
        )}
        <div className="flex justify-end gap-2">
          <Button type="button" variant="ghost" size="sm" onClick={cancel}>
            {t("secrets.cancel")}
          </Button>
          <Button type="submit" size="sm" disabled={!complete}>
            {t(
              busy
                ? "secrets.adding"
                : kind === SecretKind.KindHTTP && ask.asked
                  ? "address.confirmAdd"
                  : "secrets.add",
            )}
          </Button>
        </div>
      </fieldset>
    </form>
  );
}

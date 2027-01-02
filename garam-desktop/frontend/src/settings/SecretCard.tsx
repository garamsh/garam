import { useBusyHands } from "@garam/design/hooks/use-handed";
import { modelLabel } from "@garam/design/lib/models";
import {
  SETTINGS_BOX,
  SettingsButton,
  SettingsRow,
} from "@garam/design/settings/frame";
import { Button } from "@garam/design/ui/button";
import { useUnsaved } from "@garam/design/settings/unsaved";
import { useState } from "react";

import {
  type HubCore,
  type ModelUsage,
  type Participant,
  type Secret,
  type SecretAnswer,
  SecretKind,
  SecretState,
  type SiteAddress,
} from "../core/hub";
import { useFormat, useLanguage, useT } from "../i18n";
import { message } from "../lib/message";
import type { Word } from "../messages.en";
import { PlaceLabel, placeOf } from "./secretPlace";
import { clock, dayLimitEnds } from "../bots/state";
import { SiteAddressNotice, SiteAsk, useSiteAsk } from "../inbox/SiteAddress";
import { replacedKeys, setBotKey } from "../bots/botKeys";
import { countsTokens, keysFor } from "../bots/botModels";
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
import { CLAUDE } from "./ClaudeLogins";

// The engine a bot's record names, where it names none the default.
const engineOf = (bot: Participant) => bot.harness || CLAUDE;

export function SecretCard({
  core,
  secret,
  names,
  noKeyBots,
  bots,
  labels,
  secrets,
  waiting,
  readAddresses,
  changed,
}: {
  core: HubCore;
  secret: Secret;
  names: (id: string) => string;
  // The bots no model key can reach, by name.
  noKeyBots: string[];
  // This PC's bots, and every secret, of which a bot given a model key
  // holds the one it replaces.
  bots: Participant[];
  labels: Map<string, string>;
  secrets: Secret[];
  // The addresses of its sites that wait for the owner.
  waiting: SiteAddress[];
  readAddresses: () => void;
  changed: () => void;
}) {
  const t = useT();
  const format = useFormat();
  // The field's text while the sites are being changed.
  const [draft, setDraft] = useState<string>();
  useBusyHands(draft !== undefined);
  const [removing, setRemoving] = useState(false);
  // The bot chosen to be given it, while one is being chosen.
  const [giving, setGiving] = useState<string>();
  const [busy, setBusy] = useState(false);
  const [failure, setFailure] = useState<string>();
  const ask = useSiteAsk(core);
  const sites = secret.sites ?? [];
  const uses = secret.uses ?? [];
  const model = secret.kind === SecretKind.KindModel;
  const http = secret.kind === SecretKind.KindHTTP;
  const allowed = secret.allowedModels ?? [];
  // The fields' text while a model key's options are being changed.
  const [options, setOptions] = useState<{
    models: string;
    tokens: string;
  }>();
  useUnsaved(
    (draft !== undefined && draft !== sites.join("\n")) ||
      (!!options &&
        (options.models !== allowed.join("\n") ||
          options.tokens !== String(secret.limits.tokensPerDay || ""))),
  );

  const step = (
    failed: Word,
    call: () => Promise<SecretAnswer>,
    done: () => void,
  ) => {
    setBusy(true);
    setFailure(undefined);
    call()
      .then(
        (answer) => {
          if (answer.state === SecretState.SecretGatewayRefused) {
            // The keyring took the step and the gateway did not.
            done();
            changed();
            setFailure(unanswered(t, answer));
            return;
          }
          if (answer.state !== SecretState.SecretDone) {
            setFailure(unanswered(t, answer));
            return;
          }
          done();
          changed();
        },
        (error) => setFailure(t(failed, { reason: message(error) })),
      )
      .finally(() => setBusy(false));
  };
  const save = async (event: React.FormEvent) => {
    event.preventDefault();
    if (draft === undefined || !sitesOf(draft).length) return;
    setBusy(true);
    if (!ask.asked && (await ask.check(sitesOf(draft)))) return setBusy(false);
    step(
      "secrets.changeFailed",
      // An empty value keeps the one the keyring holds.
      () =>
        core.changeSecret(secret.id, {
          name: secret.name,
          value: "",
          sites: sitesOf(draft),
          allowedModels: allowed,
          limits: secret.limits,
        }),
      () => {
        setDraft(undefined);
        ask.clear();
        // One not kept is asked for again in the Inbox.
        ask.confirm().then(readAddresses, () => {});
      },
    );
  };
  const saveOptions = (event: React.FormEvent) => {
    event.preventDefault();
    if (!options || !validLimit(options.tokens)) return;
    step(
      "secrets.optionsFailed",
      () =>
        core.changeSecret(secret.id, {
          name: secret.name,
          value: "",
          sites,
          allowedModels: modelsOf(options.models),
          limits: { tokensPerDay: limitOf(options.tokens) },
        }),
      () => setOptions(undefined),
    );
  };
  // Who may be given it and was not.
  const others = bots.filter(
    (bot) =>
      secret.kind !== SecretKind.KindOther &&
      !uses.some((use) => use.bot === bot.id) &&
      (!model || keysFor(engineOf(bot), [secret]).length > 0),
  );
  const chosen = others.find((each) => each.id === giving);
  // The keys the chosen bot holds that this one takes the place of.
  const replaced = chosen
    ? replacedKeys(engineOf(chosen), secrets, chosen.id, secret)
    : [];
  const give = async (event: React.FormEvent) => {
    event.preventDefault();
    const bot = chosen;
    if (!bot) return;
    setBusy(true);
    setFailure(undefined);
    try {
      // A site at an address inside a network is confirmed first.
      if (http) {
        if (ask.asked) await ask.confirm();
        else if (await ask.check(sites)) return;
      }
      if (model) {
        await setBotKey(core, bot.id, engineOf(bot), secrets, secret);
      } else {
        await core.giveSecret(secret.id, bot.id);
      }
      close();
    } catch (error) {
      setFailure(t("secrets.giveFailed", { reason: message(error, t) }));
    } finally {
      setBusy(false);
      changed();
    }
  };
  const close = () => {
    setGiving(undefined);
    ask.clear();
    setDraft(undefined);
    ask.clear();
    setOptions(undefined);
    setRemoving(false);
    setFailure(undefined);
  };
  const takeBack = (bot: string) => {
    setBusy(true);
    setFailure(undefined);
    core
      .takeBackSecret(secret.id, bot)
      .then(changed, (error) =>
        setFailure(t("secrets.takeBackFailed", { reason: message(error) })),
      )
      .finally(() => setBusy(false));
  };

  return (
    <article aria-label={secret.name} className={SETTINGS_BOX}>
      <SettingsRow
        title={<h3 className="break-words">{secret.name}</h3>}
        detail={
          <span className="flex gap-3">
            <span>{t(`secrets.kind.${secret.kind}` as Word)}</span>
            {model && (
              <span>{t(`secrets.provider.${secret.provider}` as Word)}</span>
            )}
          </span>
        }
      >
        {draft === undefined &&
          options === undefined &&
          giving === undefined &&
          !removing && (
            <div className="flex gap-2">
              {others.length > 0 && (
                <SettingsButton
                  aria-label={t("secrets.giveNamed", { name: secret.name })}
                  onClick={() => setGiving(others[0]!.id)}
                >
                  {t("secrets.give")}
                </SettingsButton>
              )}
              {http && (
                <SettingsButton onClick={() => setDraft(sites.join("\n"))}>
                  {t("secrets.editSites")}
                </SettingsButton>
              )}
              {/* The gateway counts no tokens of Bedrock or Vertex AI. */}
              {model && countsTokens(secret.provider) && (
                <SettingsButton
                  onClick={() =>
                    setOptions({
                      models: allowed.join("\n"),
                      tokens: String(secret.limits.tokensPerDay || ""),
                    })
                  }
                >
                  {t("secrets.editOptions")}
                </SettingsButton>
              )}
              <SettingsButton onClick={() => setRemoving(true)}>
                {t("secrets.remove")}
              </SettingsButton>
            </div>
          )}
      </SettingsRow>
      {/* Gone where the secret has nothing but its row. */}
      <div className="flex flex-col gap-3 px-4.5 py-3 empty:hidden">
        {secret.kind === SecretKind.KindOther && (
          <p role="note" className="text-xs text-muted-foreground">
            {t("secrets.noRoute")}
          </p>
        )}
        {model && options === undefined && (
          <>
            {allowed.length > 0 && (
              <ul
                aria-label={t("secrets.allowedModels")}
                className="flex flex-wrap gap-1"
              >
                {allowed.map((m) => (
                  <li
                    key={m}
                    className="rounded-md bg-muted px-1.5 py-0.5 text-xs break-all"
                  >
                    {modelLabel(m).name}
                  </li>
                ))}
              </ul>
            )}
            {secret.limits.tokensPerDay > 0 && (
              <p className="text-xs text-muted-foreground">
                {t("secrets.tokensLimit", {
                  count: secret.limits.tokensPerDay,
                  time: clock(dayLimitEnds(), format.time),
                })}
              </p>
            )}
            {secret.unread && (
              <p role="status" className="text-xs text-danger">
                {t("secrets.usageUnread")}
              </p>
            )}
          </>
        )}
        {options !== undefined && (
          <form onSubmit={saveOptions} aria-label={t("secrets.changeOptions")}>
            <fieldset disabled={busy} className="flex flex-col gap-2">
              <ModelOptions
                provider={secret.provider}
                models={options.models}
                setModels={(models) => setOptions({ ...options, models })}
                tokens={options.tokens}
                setTokens={(tokens) => setOptions({ ...options, tokens })}
              />
              <div className="flex justify-end gap-2">
                <Button type="button" variant="ghost" size="sm" onClick={close}>
                  {t("secrets.cancel")}
                </Button>
                <Button
                  type="submit"
                  size="sm"
                  disabled={!validLimit(options.tokens)}
                >
                  {t("secrets.save")}
                </Button>
              </div>
            </fieldset>
          </form>
        )}
        {!http ? null : draft === undefined ? (
          <ul aria-label={t("secrets.sites")} className="flex flex-wrap gap-1">
            {sites.map((site) => (
              <li
                key={site}
                className="rounded-md bg-muted px-1.5 py-0.5 font-mono text-xs break-all"
              >
                {site}
              </li>
            ))}
          </ul>
        ) : (
          <form onSubmit={save} aria-label={t("secrets.changeSites")}>
            <fieldset disabled={busy} className="flex flex-col gap-2">
              <SitesField
                value={draft}
                onChange={(text) => {
                  setDraft(text);
                  ask.clear();
                }}
              />
              {ask.asked && <SiteAsk asked={ask.asked} />}
              <div className="flex justify-end gap-2">
                <Button type="button" variant="ghost" size="sm" onClick={close}>
                  {t("secrets.cancel")}
                </Button>
                <Button
                  type="submit"
                  size="sm"
                  disabled={!sitesOf(draft).length}
                >
                  {t(ask.asked ? "address.confirmSave" : "secrets.save")}
                </Button>
              </div>
            </fieldset>
          </form>
        )}
        {waiting.map((one) => (
          <SiteAddressNotice
            key={one.host}
            core={core}
            one={one}
            done={readAddresses}
          />
        ))}
        {uses.length > 0 && (
          <ul aria-label={t("secrets.givenTo")} className="flex flex-col gap-1">
            {uses.map((use) => (
              <li key={use.bot} className="flex flex-col gap-1 text-sm">
                <div className="flex items-center gap-2">
                  {names(use.bot)}
                  <PlaceLabel place={placeOf(secret.kind)} />
                  {use.spent && (
                    <span className="text-xs text-danger">
                      {t("secrets.spent")}
                    </span>
                  )}
                  <Button
                    variant="ghost"
                    size="sm"
                    className="ml-auto"
                    disabled={busy}
                    aria-label={t("secrets.takeBackNamed", {
                      name: secret.name,
                      bot: names(use.bot),
                    })}
                    onClick={() => takeBack(use.bot)}
                  >
                    {t("secrets.takeBack")}
                  </Button>
                </div>
                {model && (
                  <UsageList bot={names(use.bot)} usage={use.usage ?? []} />
                )}
              </li>
            ))}
          </ul>
        )}
        {model && uses.some((use) => (use.usage ?? []).length > 0) && (
          <p className="text-xs text-muted-foreground">
            {t("secrets.usageNote")}
          </p>
        )}
        {giving !== undefined && (
          <form
            onSubmit={give}
            aria-label={t("secrets.giveNamed", { name: secret.name })}
          >
            <fieldset disabled={busy} className="flex flex-col gap-2">
              <label className="flex flex-col gap-1.5 text-sm font-medium">
                {t("secrets.giveBot")}
                <select
                  value={giving}
                  onChange={(event) => {
                    setGiving(event.target.value);
                    ask.clear();
                  }}
                  className={SELECT}
                >
                  {others.map((bot) => (
                    <option key={bot.id} value={bot.id}>
                      {labels.get(bot.id)}
                    </option>
                  ))}
                </select>
              </label>
              {ask.asked && <SiteAsk asked={ask.asked} />}
              {chosen && model && (
                <p className="text-xs text-muted-foreground">
                  {replaced.length > 0
                    ? t("secrets.giveReplaces", {
                        bot: labels.get(chosen.id)!,
                        old: replaced.map((each) => each.name).join(", "),
                      })
                    : t("secrets.giveBills", { bot: labels.get(chosen.id)! })}
                </p>
              )}
              <div className="flex justify-end gap-2">
                <Button type="button" variant="ghost" size="sm" onClick={close}>
                  {t("secrets.cancel")}
                </Button>
                <Button type="submit" size="sm">
                  {t(ask.asked ? "address.confirmGrant" : "secrets.giveAction")}
                </Button>
              </div>
            </fieldset>
          </form>
        )}
        {model && noKeyBots.length > 0 && (
          <p className="text-xs text-muted-foreground">
            {t("secrets.modelKeyNote", { bots: noKeyBots.join(", ") })}
          </p>
        )}
        {failure && (
          <p role="alert" className="text-xs text-danger">
            {failure}
          </p>
        )}
        {removing && (
          <div
            role="group"
            aria-label={t("secrets.removeAsk", { name: secret.name })}
            className="flex flex-col gap-2 rounded-lg border px-3 py-2"
          >
            <p className="text-sm">
              {t("secrets.removeWarn", { name: secret.name })}
            </p>
            <div className="flex justify-end gap-2">
              <Button
                variant="outline"
                size="sm"
                disabled={busy}
                onClick={close}
              >
                {t("secrets.keep")}
              </Button>
              <Button
                variant="destructive"
                size="sm"
                disabled={busy}
                onClick={() =>
                  step(
                    "secrets.removeFailed",
                    () => core.removeSecret(secret.id),
                    close,
                  )
                }
              >
                {t("secrets.removeNamed", { name: secret.name })}
              </Button>
            </div>
          </div>
        )}
      </div>
    </article>
  );
}

// What a bot used of each model through a model key, as the LLM
// gateway reported it: information only, never part of a plan. Nothing
// shows where no report came.
function UsageList({ bot, usage }: { bot: string; usage: ModelUsage[] }) {
  const t = useT();
  const format = useFormat();
  const { spoken } = useLanguage();
  if (usage.length === 0) return null;
  const n = (count: number) => count.toLocaleString(spoken);
  return (
    <ul
      aria-label={t("secrets.usage", { bot })}
      className="flex flex-col gap-0.5 pl-2 text-xs text-muted-foreground"
    >
      {usage.map((u) => (
        <li key={u.model}>
          <span className="font-mono">{u.model}</span>{" "}
          {t("secrets.usageLine", {
            requests: n(u.requests),
            input: n(u.inputTokens),
            output: n(u.outputTokens),
            refused: n(u.refused),
            since: format.date(u.since),
          })}
          {u.unreadRequests > 0 &&
            ` ${t("secrets.usageMissing", { requests: n(u.unreadRequests) })}`}
        </li>
      ))}
    </ul>
  );
}

import { useBusyHands } from "@garam/design/hooks/use-handed";
import { engineModels, modelLabel } from "@garam/design/lib/models";
import {
  SETTINGS_BOX,
  SettingsButton,
  SettingsFailure,
  SettingsList,
  SettingsRow,
  SettingsSection,
  SettingsEmpty,
} from "@garam/design/settings/frame";
import { Button } from "@garam/design/ui/button";
import { Input } from "@garam/design/ui/input";
import { Textarea } from "@garam/design/ui/textarea";
import { useUnsaved } from "@garam/design/settings/unsaved";
import { useEffect, useState } from "react";

import {
  type HubCore,
  Kind,
  type ModelUsage,
  type OrgKeys,
  type Participant,
  type Secret,
  type SecretAnswer,
  SecretKind,
  SecretProvider,
  SecretState,
  type SiteAddress,
} from "../core/hub";
import { useFormat, useLanguage, useT } from "../i18n";
import { message } from "../lib/message";
import type { Word } from "../messages.en";
import type { Core } from "../core/place";
import { nameOf } from "../lib/names";
import { loginPlaceOf, PlaceLabel, placeOf } from "./secretPlace";
import { clock, dayLimitEnds } from "../bots/state";
import {
  isOf,
  SiteAddressNotice,
  SiteAsk,
  says,
  useSiteAsk,
} from "../inbox/SiteAddress";
import { usePolled } from "../lib/usePolled";
import { WorkspaceKind, worksApart } from "../bots/workspaceKind";
import { replacedKeys, setBotKey } from "../bots/botKeys";
import { keysFor } from "../bots/botModels";

// The select the forms of this screen share.
const SELECT = "h-9 rounded-md border bg-background px-2 text-sm font-normal";

// The engine whose login lives in a bot's Claude account, which a bot
// that names none runs on.
const CLAUDE = "claude-code";

// The engine a bot's record names, where it names none the default.
const engineOf = (bot: Participant) => bot.harness || CLAUDE;

// The engine that signs in with a Google login alone and cannot be
// pointed at a model API, so no model key reaches a bot on it.
const ANTIGRAVITY = "antigravity";

// What the owner does about a step a secret's answer did not take.
const unanswered = (t: ReturnType<typeof useT>, answer: SecretAnswer) => {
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
const sitesOf = (text: string) => text.split(/[\s,]+/).filter(Boolean);

// The models typed in the field, one to a line.
const modelsOf = (text: string) =>
  text
    .split("\n")
    .map((line) => line.trim())
    .filter(Boolean);

// A limit typed in a field: none is 0, which the core keeps as no limit.
// NaN is no number, which the core is not asked.
const limitOf = (text: string) => (text.trim() === "" ? 0 : Number(text));
const validLimit = (text: string) => {
  const n = limitOf(text);
  return Number.isInteger(n) && n >= 0;
};

// The owner's secrets: each one's name, the sites its value may go to
// and the bots given it. A value goes in once and is never read back.
export function Secrets({
  core,
}: {
  core: HubCore &
    Pick<Core, "workspaceDefault" | "registrations" | "organizations">;
}) {
  const t = useT();
  const { data: secrets, failure, refresh } = usePolled(core.secrets);
  const { data: participants } = usePolled(core.participants);
  const { data: addresses, refresh: readAddresses } = usePolled(
    core.siteAddresses,
  );
  const waiting = (addresses ?? []).filter(says);
  const names = nameOf(participants);
  const [adding, setAdding] = useState(false);
  // Where a bot with no kind of its own works.
  const [fallback, setFallback] = useState<WorkspaceKind>();
  useEffect(() => {
    core.workspaceDefault().then(setFallback, () => {});
  }, [core]);
  // Where the bot works: its own kind, or the PC's default where it
  // names none, which is unknown until the default is known.
  const kindOf = (bot: string): WorkspaceKind | undefined =>
    participants?.find((p) => p.id === bot)?.workspaceKind || fallback;
  // The bots no model key can reach: the ones on a harness that signs
  // in on its own and cannot be pointed at a model API.
  const bots = (participants ?? []).filter((p) => p.kind === Kind.KindBot);
  const { data: registrations } = usePolled(core.registrations);
  const { data: overview } = usePolled(core.organizations);
  // The organization each registered bot works, or worked, for.
  const orgs = new Map(
    (registrations ?? [])
      .filter((each) => each.bot)
      .map((each) => [each.bot, each.organization]),
  );
  // A bot's name, with what tells it from another of the same name.
  const orgName = (id: string) =>
    overview?.joined?.find((each) => each.id === id)?.name ?? id;
  const told = (bot: Participant) => {
    const org = orgs.get(bot.id);
    return org ? orgName(org) : bot.role;
  };
  const labels = new Map(
    bots.map((bot) => {
      const same = bots.filter((each) => each.name === bot.name);
      if (same.length < 2) return [bot.id, bot.name];
      const more = told(bot);
      const alike = same.filter((each) => told(each) === more).length > 1;
      const parts = [bot.name, more, alike || !more ? bot.id : ""];
      return [bot.id, parts.filter(Boolean).join(" · ")];
    }),
  );
  // Those a secret can be given to. The daemon puts no model key into a
  // bot's own workspace, and the hub gives a bot of an organization no
  // HTTP secret of the owner's.
  const takers = (kind: SecretKind) =>
    bots.filter((bot) => {
      if (kind === SecretKind.KindModel) {
        const where = kindOf(bot.id);
        return where !== undefined && !worksApart(where);
      }
      return registrations !== undefined && !orgs.has(bot.id);
    });
  const noKeyBots = (participants ?? [])
    .filter((p) => p.kind === Kind.KindBot && p.harness === ANTIGRAVITY)
    .map((p) => names(p.id));

  return (
    <SettingsSection
      id="secrets"
      title={t("secrets.title")}
      action={
        !adding && (
          <SettingsButton onClick={() => setAdding(true)}>
            {t("secrets.new")}
          </SettingsButton>
        )
      }
    >
      <p className="text-sm text-muted-foreground">{t("secrets.kept")}</p>
      {failure && (
        <SettingsFailure>
          {t("secrets.unreadable", { reason: failure })}
        </SettingsFailure>
      )}
      {/* A service of this PC's settings has no secret here. */}
      {waiting
        .filter(
          (one) =>
            secrets && !secrets.some((each) => isOf(one, each.sites ?? [])),
        )
        .map((one) => (
          <div key={one.host} className={`${SETTINGS_BOX} px-4.5 py-3`}>
            <SiteAddressNotice core={core} one={one} done={readAddresses} />
          </div>
        ))}
      {adding && (
        <NewSecretForm
          core={core}
          added={() => {
            setAdding(false);
            refresh();
          }}
          cancel={() => setAdding(false)}
        />
      )}
      {secrets?.length === 0 && (
        <SettingsEmpty>{t("secrets.none")}</SettingsEmpty>
      )}
      {secrets?.map((secret) => (
        <SecretCard
          key={secret.id}
          core={core}
          secret={secret}
          names={names}
          noKeyBots={noKeyBots}
          bots={takers(secret.kind)}
          labels={labels}
          secrets={secrets ?? []}
          waiting={waiting.filter((one) => isOf(one, secret.sites ?? []))}
          readAddresses={readAddresses}
          changed={refresh}
        />
      ))}
      <ClaudeLogins
        bots={(participants ?? []).filter(
          (p) => p.kind === Kind.KindBot && (p.harness || CLAUDE) === CLAUDE,
        )}
        kindOf={kindOf}
      />
      <OrganizationKeys read={core.orgKeys} />
    </SettingsSection>
  );
}

function SitesField({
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
function ModelOptions({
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
      {/* A Foundry resource's are what Claude Code's settings name. */}
      {provider !== SecretProvider.ProviderFoundry && (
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

function NewSecretForm({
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
          // A secret the gateway did not take is kept in the keyring all
          // the same, and the core tries the gateway again at its next
          // start, so it is added.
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

function SecretCard({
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
              {model && (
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

// The bots that sign in to Claude Code, each with where its login lives.
// garam holds no login, so a place is all there is to show.
function ClaudeLogins({
  bots,
  kindOf,
}: {
  bots: Participant[];
  kindOf: (bot: string) => WorkspaceKind | undefined;
}) {
  const t = useT();
  if (bots.length === 0) return null;
  return (
    <SettingsSection title={t("secrets.login")}>
      <p className="text-sm text-muted-foreground">{t("secrets.loginAbout")}</p>
      <SettingsList label={t("secrets.login")}>
        {bots.map((bot) => (
          <li key={bot.id}>
            <SettingsRow title={bot.name}>
              <PlaceLabel place={loginPlaceOf(kindOf(bot.id))} />
            </SettingsRow>
          </li>
        ))}
      </SettingsList>
    </SettingsSection>
  );
}

// Why a route cannot be used, as the cluster said: its key is missing,
// it was refused, or the cluster has not said (ADR-0341).
function notReady(key: NonNullable<OrgKeys["keys"]>[number]): Word {
  if (key.reason === "KeyMissing") return "orgKeys.KeyMissing";
  if (key.ready === "False") return "orgKeys.Rejected";
  return "orgKeys.Unknown";
}

// Each organization's API keys by name, read-only. An organization
// registers its keys on its own cluster and garam knows only their
// names, so nothing here takes or shows a value (ADR-0324). Nothing
// shows while the owner is in no organization.
function OrganizationKeys({ read }: { read: () => Promise<OrgKeys[]> }) {
  const t = useT();
  const { data: orgs } = usePolled(read);
  if (!orgs?.length) return null;
  return (
    <SettingsSection title={t("orgKeys.title")}>
      <p className="text-sm text-muted-foreground">{t("orgKeys.about")}</p>
      {orgs.map((org) => {
        const keys = org.keys ?? [];
        return (
          <div
            key={org.org}
            className="flex flex-col gap-1 rounded-xl border bg-card px-4.5 py-3"
          >
            <h3 className="text-sm font-medium">{org.orgName || org.org}</h3>
            {org.failure ? (
              <p role="alert" className="text-xs text-danger">
                {t("orgKeys.unreadable", { reason: message(org.failure, t) })}
              </p>
            ) : keys.length === 0 ? (
              <p className="text-xs text-muted-foreground">
                {t("orgKeys.none")}
              </p>
            ) : (
              <ul
                aria-label={t("orgKeys.of", { org: org.orgName || org.org })}
                className="flex flex-col gap-1"
              >
                {keys.map((key) => (
                  <li
                    key={`${key.cluster}/${key.name}`}
                    className="flex flex-wrap items-center gap-x-2 text-sm"
                  >
                    <span className="font-mono">{key.name}</span>
                    <span className="text-xs text-muted-foreground">
                      {t("orgKeys.on", {
                        provider: key.provider,
                        cluster: key.cluster,
                      })}
                    </span>
                    {key.ready !== "True" && (
                      <span className="text-xs text-danger">
                        {t(notReady(key))}
                        {key.message && `: ${key.message}`}
                      </span>
                    )}
                  </li>
                ))}
              </ul>
            )}
          </div>
        );
      })}
    </SettingsSection>
  );
}

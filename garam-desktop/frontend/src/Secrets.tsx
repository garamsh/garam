import { Badge } from "@garam/design/ui/badge";
import { Button } from "@garam/design/ui/button";
import { Input } from "@garam/design/ui/input";
import { Textarea } from "@garam/design/ui/textarea";
import { useState } from "react";

import {
  type HubCore,
  type Secret,
  type SecretAnswer,
  SecretState,
} from "./hub";
import { useT } from "./i18n";
import { message } from "./message";
import type { Word } from "./messages.en";
import { nameOf } from "./names";
import { usePolled } from "./usePolled";

// What the owner does about a step a secret's answer did not take.
const unanswered = (t: ReturnType<typeof useT>, answer: SecretAnswer) => {
  switch (answer.state) {
    case SecretState.SecretNoKeyring:
      return t("secrets.noKeyring");
    case SecretState.SecretKeyringLocked:
      return t("secrets.locked");
    case SecretState.SecretKeyringRefused:
      return t("secrets.refused", { detail: answer.detail });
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

// The owner's secrets: each one's name, the sites its value may go to
// and the bots given it. A value goes in once and is never read back.
export function Secrets({ core }: { core: HubCore }) {
  const t = useT();
  const { data: secrets, failure, refresh } = usePolled(core.secrets);
  const names = nameOf(usePolled(core.participants).data);
  const [adding, setAdding] = useState(false);

  return (
    <section aria-label={t("secrets.title")} className="flex flex-col gap-3">
      <div className="flex items-center gap-3 pt-2">
        <h1 className="text-2xl font-bold tracking-tight">
          {t("secrets.title")}
        </h1>
        {!adding && (
          <Button
            variant="outline"
            size="sm"
            className="ml-auto"
            onClick={() => setAdding(true)}
          >
            {t("secrets.new")}
          </Button>
        )}
      </div>
      <p className="text-sm text-muted-foreground">{t("secrets.kept")}</p>
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {t("secrets.unreadable", { reason: failure })}
        </p>
      )}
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
        <p className="text-sm text-muted-foreground">{t("secrets.none")}</p>
      )}
      {secrets?.map((secret) => (
        <SecretCard
          key={secret.id}
          core={core}
          secret={secret}
          names={names}
          changed={refresh}
        />
      ))}
    </section>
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
  const [sites, setSites] = useState("");
  const [busy, setBusy] = useState(false);
  const [failure, setFailure] = useState<string>();
  const complete =
    name.trim() !== "" && value !== "" && !!sitesOf(sites).length;

  const submit = (event: React.FormEvent) => {
    event.preventDefault();
    if (!complete) return;
    setBusy(true);
    setFailure(undefined);
    core.addSecret({ name, value, sites: sitesOf(sites) }).then(
      (answer) => {
        if (answer.state === SecretState.SecretDone) return added();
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
        <SitesField value={sites} onChange={setSites} />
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
            {busy ? t("secrets.adding") : t("secrets.add")}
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
  changed,
}: {
  core: HubCore;
  secret: Secret;
  names: (id: string) => string;
  changed: () => void;
}) {
  const t = useT();
  // The field's text while the sites are being changed.
  const [draft, setDraft] = useState<string>();
  const [removing, setRemoving] = useState(false);
  const [busy, setBusy] = useState(false);
  const [failure, setFailure] = useState<string>();
  const sites = secret.sites ?? [];
  const uses = secret.uses ?? [];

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
  const save = (event: React.FormEvent) => {
    event.preventDefault();
    if (draft === undefined || !sitesOf(draft).length) return;
    step(
      "secrets.changeFailed",
      // An empty value keeps the one the keyring holds.
      () =>
        core.changeSecret(secret.id, {
          name: secret.name,
          value: "",
          sites: sitesOf(draft),
        }),
      () => setDraft(undefined),
    );
  };
  const close = () => {
    setDraft(undefined);
    setRemoving(false);
    setFailure(undefined);
  };

  return (
    <article
      aria-label={secret.name}
      className="flex flex-col gap-3 rounded-xl border bg-card px-4 py-3"
    >
      <h2 className="text-sm font-semibold break-words">{secret.name}</h2>
      {draft === undefined ? (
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
            <SitesField value={draft} onChange={setDraft} />
            <div className="flex justify-end gap-2">
              <Button type="button" variant="ghost" size="sm" onClick={close}>
                {t("secrets.cancel")}
              </Button>
              <Button type="submit" size="sm" disabled={!sitesOf(draft).length}>
                {t("secrets.save")}
              </Button>
            </div>
          </fieldset>
        </form>
      )}
      {uses.length > 0 && (
        <ul aria-label={t("secrets.givenTo")} className="flex flex-col gap-1">
          {uses.map((use) => (
            <li key={use.bot} className="flex items-center gap-2 text-sm">
              {names(use.bot)}
              {!use.protected && (
                <>
                  <Badge variant="destructive">
                    {t("secrets.notProtected")}
                  </Badge>
                  <span className="font-mono text-xs text-muted-foreground">
                    {use.env}
                  </span>
                </>
              )}
            </li>
          ))}
        </ul>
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
            <Button variant="outline" size="sm" disabled={busy} onClick={close}>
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
      {draft === undefined && !removing && (
        <div className="flex justify-end gap-2">
          <Button
            variant="outline"
            size="sm"
            onClick={() => setDraft(sites.join("\n"))}
          >
            {t("secrets.editSites")}
          </Button>
          <Button variant="outline" size="sm" onClick={() => setRemoving(true)}>
            {t("secrets.remove")}
          </Button>
        </div>
      )}
    </article>
  );
}

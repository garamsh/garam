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
import { message } from "./message";
import { nameOf } from "./names";
import { usePolled } from "./usePolled";

// What the owner does about a step a secret's answer did not take.
const unanswered = (answer: SecretAnswer) => {
  switch (answer.state) {
    case SecretState.SecretNoKeyring:
      return "This computer has no keyring to keep a secret in. Install and start a Secret Service keyring, such as GNOME Keyring, then try again.";
    case SecretState.SecretKeyringLocked:
      return "The keyring is locked. Unlock it when your computer asks, then try again.";
    case SecretState.SecretKeyringRefused:
      return `The keyring refused: ${answer.detail}`;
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
  const { data: secrets, failure, refresh } = usePolled(core.secrets);
  const names = nameOf(usePolled(core.participants).data);
  const [adding, setAdding] = useState(false);

  return (
    <section aria-label="Secrets" className="flex flex-col gap-3">
      <div className="flex items-center gap-3 pt-2">
        <h1 className="text-2xl font-bold tracking-tight">Secrets</h1>
        {!adding && (
          <Button
            variant="outline"
            size="sm"
            className="ml-auto"
            onClick={() => setAdding(true)}
          >
            New secret
          </Button>
        )}
      </div>
      <p className="text-sm text-muted-foreground">
        Values stay in your computer’s keyring and are never shown again.
      </p>
      {failure && (
        <p role="alert" className="text-xs text-danger">
          Couldn’t read the secrets: {failure}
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
        <p className="text-sm text-muted-foreground">No secrets yet.</p>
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
  return (
    <label className="flex flex-col gap-1.5 text-sm font-medium">
      Allowed sites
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
        setFailure(unanswered(answer));
        setBusy(false);
      },
      (error) => {
        setFailure(`Couldn’t add the secret: ${message(error)}`);
        setBusy(false);
      },
    );
  };

  return (
    <form
      onSubmit={submit}
      aria-label="New secret"
      className="rounded-xl border bg-card p-4"
    >
      <fieldset disabled={busy} className="flex flex-col gap-4">
        <label className="flex flex-col gap-1.5 text-sm font-medium">
          Name
          <Input
            value={name}
            onChange={(event) => setName(event.target.value)}
            className="font-normal"
          />
        </label>
        <label className="flex flex-col gap-1.5 text-sm font-medium">
          Value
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
            Cancel
          </Button>
          <Button type="submit" size="sm" disabled={!complete}>
            {busy ? "Adding…" : "Add secret"}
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
  // The field's text while the sites are being changed.
  const [draft, setDraft] = useState<string>();
  const [removing, setRemoving] = useState(false);
  const [busy, setBusy] = useState(false);
  const [failure, setFailure] = useState<string>();
  const sites = secret.sites ?? [];
  const uses = secret.uses ?? [];

  const step = (
    what: string,
    call: () => Promise<SecretAnswer>,
    done: () => void,
  ) => {
    setBusy(true);
    setFailure(undefined);
    call()
      .then(
        (answer) => {
          if (answer.state !== SecretState.SecretDone) {
            setFailure(unanswered(answer));
            return;
          }
          done();
          changed();
        },
        (error) => setFailure(`Couldn’t ${what}: ${message(error)}`),
      )
      .finally(() => setBusy(false));
  };
  const save = (event: React.FormEvent) => {
    event.preventDefault();
    if (draft === undefined || !sitesOf(draft).length) return;
    step(
      "change the sites",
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
        <ul aria-label="Allowed sites" className="flex flex-wrap gap-1">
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
        <form onSubmit={save} aria-label="Change allowed sites">
          <fieldset disabled={busy} className="flex flex-col gap-2">
            <SitesField value={draft} onChange={setDraft} />
            <div className="flex justify-end gap-2">
              <Button type="button" variant="ghost" size="sm" onClick={close}>
                Cancel
              </Button>
              <Button type="submit" size="sm" disabled={!sitesOf(draft).length}>
                Save
              </Button>
            </div>
          </fieldset>
        </form>
      )}
      {uses.length > 0 && (
        <ul aria-label="Bots given it" className="flex flex-col gap-1">
          {uses.map((use) => (
            <li key={use.bot} className="flex items-center gap-2 text-sm">
              {names(use.bot)}
              {!use.protected && (
                <>
                  <Badge variant="destructive">Not protected</Badge>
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
          aria-label={`Remove ${secret.name}?`}
          className="flex flex-col gap-2 rounded-lg border px-3 py-2"
        >
          <p className="text-sm">
            Remove {secret.name}? Every bot loses it, and its value leaves the
            keyring.
          </p>
          <div className="flex justify-end gap-2">
            <Button variant="outline" size="sm" disabled={busy} onClick={close}>
              Keep it
            </Button>
            <Button
              variant="destructive"
              size="sm"
              disabled={busy}
              onClick={() =>
                step(
                  "remove the secret",
                  () => core.removeSecret(secret.id),
                  close,
                )
              }
            >
              Remove {secret.name}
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
            Edit sites
          </Button>
          <Button variant="outline" size="sm" onClick={() => setRemoving(true)}>
            Remove
          </Button>
        </div>
      )}
    </article>
  );
}

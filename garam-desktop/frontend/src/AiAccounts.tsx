import { Button } from "@garam/design/ui/button";
import { Input } from "@garam/design/ui/input";
import { useCallback, useContext, useEffect, useState } from "react";

import { AccountSignIn, NEW_ACCOUNT } from "./AccountSignIn";
import { ClaudeLogin } from "./ClaudeLogin";
import { useFormat, useT } from "./i18n";
import { codeOf, message } from "./message";
import type { AccountsAnswer, Core, EngineAccount } from "./place";
import { PlaceStateContext } from "./PlaceState";

// The engines the panel shows: Claude Code, whose further accounts are
// folders the person signs in to (ADR 0077), and Codex and opencode,
// which run on the PC's one login of their own (ADR 0099).
const HARNESSES = ["claude-code", "codex", "opencode"];

// The engine whose accounts the app signs in itself, over the daemon's
// session; the others are signed in with the engine's own command.
const SIGNED_IN_HERE = "claude-code";

// The codes of a daemon this account cannot use at all, which the
// Claude login above the engines already says once.
const PLACE_REFUSED = ["place.unreachable", "place.not_admitted"];

// The AI accounts of Settings: this PC's Claude login and, under it,
// the engines' accounts, read again when the login is.
export function AiSettings({ core }: { core: Core }) {
  const [checks, setChecks] = useState(0);
  return (
    <>
      <ClaudeLogin
        core={core}
        waiting={false}
        always
        checked={() => setChecks((n) => n + 1)}
      />
      <AiAccounts key={checks} core={core} />
    </>
  );
}

// The accounts of every engine the place keeps accounts for, in the
// place's order, which the person changes here: the order a Bot moves
// along when an account reaches its limit or is refused. No account
// carries a credential, so the page holds none.
export function AiAccounts({ core }: { core: Core }) {
  const [names, setNames] = useState<Record<string, string>>({});
  const [commands, setCommands] = useState<Record<string, string>>({});
  useEffect(() => {
    void core.engines().then((engines) => {
      setNames(Object.fromEntries(engines.map((e) => [e.id, e.name])));
      setCommands(
        Object.fromEntries(engines.map((e) => [e.id, e.signIn.command])),
      );
    });
  }, [core]);
  return (
    <div className="flex flex-col gap-6">
      {HARNESSES.map((harness) => (
        <Engine
          key={harness}
          core={core}
          harness={harness}
          name={names[harness] ?? harness}
          command={commands[harness] ?? ""}
        />
      ))}
    </div>
  );
}

function Engine({
  core,
  harness,
  name,
  command,
}: {
  core: Core;
  harness: string;
  name: string;
  // What the owner runs to sign the engine in, where the app does not.
  command: string;
}) {
  const t = useT();
  const place = useContext(PlaceStateContext);
  const [answer, setAnswer] = useState<AccountsAnswer>();
  const [failure, setFailure] = useState<string>();
  // The daemon could not be used at all on the last call.
  const [refused, setRefused] = useState(false);

  // Whether a change is on its way: a second one waits for it, so each
  // order is built from the list the daemon last answered.
  const [busy, setBusy] = useState(false);
  // The account the open sign-in is for: "new" or an account's id.
  const [signing, setSigning] = useState<string>();
  // Whether the PC has no Claude Code to sign in with, which the Claude
  // login above the engines says.
  const [notInstalled, setNotInstalled] = useState(false);
  useEffect(() => {
    if (harness !== SIGNED_IN_HERE) return;
    void core.login().then(
      (next) => setNotInstalled(next.login?.state === "notInstalled"),
      () => setNotInstalled(false),
    );
  }, [core, harness, place]);

  // Runs a call and answers why the daemon refused it, if it did.
  const run = useCallback(
    (call: () => Promise<AccountsAnswer>): Promise<string | undefined> => {
      setBusy(true);
      return call()
        .then(
          (next) => {
            setAnswer(next);
            setFailure(undefined);
            setRefused(false);
            return undefined;
          },
          (error: unknown) => {
            setFailure(message(error, t));
            setRefused(PLACE_REFUSED.includes(codeOf(error)?.code ?? ""));
            return message(error, t);
          },
        )
        .finally(() => setBusy(false));
    },
    [t],
  );
  useEffect(() => {
    void run(() => core.listAccounts(harness));
  }, [core, harness, run, place]);

  const signedIn = useCallback(
    () => void run(() => core.listAccounts(harness)),
    [core, harness, run],
  );

  const accounts = answer?.state === "read" ? (answer.accounts ?? []) : [];
  // A place that keeps none for the engine, or a daemon too old, shows
  // nothing for it.
  if (answer && answer.state !== "read") return null;
  if ((!answer && !failure) || refused || notInstalled) return null;

  const move = (from: number, by: number) => {
    const ids = accounts.map((a) => a.id);
    ids.splice(from + by, 0, ...ids.splice(from, 1));
    void run(() => core.orderAccounts(harness, ids));
  };
  return (
    <section aria-label={name} className="flex flex-col gap-2">
      <h2 className="text-lg font-semibold">{name}</h2>
      {accounts.length > 1 && (
        <p className="text-xs text-muted-foreground">{t("aiAccounts.order")}</p>
      )}
      {failure && (
        <p role="alert" className="text-sm text-destructive">
          {failure}
        </p>
      )}
      <ul className="flex flex-col gap-2">
        {accounts.map((account, i) => (
          <Row
            key={account.id}
            account={account}
            busy={busy}
            first={i === 0}
            last={i === accounts.length - 1}
            up={() => move(i, -1)}
            down={() => move(i, 1)}
            rename={(label) =>
              run(() => core.renameAccount(harness, account.id, label))
            }
            remove={() => run(() => core.removeAccount(harness, account.id))}
            signIn={
              harness === SIGNED_IN_HERE
                ? () => setSigning(account.id)
                : undefined
            }
          />
        ))}
      </ul>
      {harness !== SIGNED_IN_HERE ? (
        <p className="text-sm text-muted-foreground">
          {t("aiAccounts.command", { command, engine: harness })}
        </p>
      ) : signing === undefined ? (
        <Button
          variant="outline"
          size="sm"
          className="self-start"
          onClick={() => setSigning(NEW_ACCOUNT)}
        >
          {t("aiAccounts.add")}
        </Button>
      ) : (
        <AccountSignIn
          key={signing}
          core={core}
          harness={harness}
          account={signing}
          onSignedIn={signedIn}
          onClose={() => setSigning(undefined)}
        />
      )}
    </section>
  );
}

function Row({
  account,
  busy,
  first,
  last,
  up,
  down,
  rename,
  remove,
  signIn,
}: {
  account: EngineAccount;
  busy: boolean;
  first: boolean;
  last: boolean;
  up: () => void;
  down: () => void;
  rename: (label: string) => Promise<string | undefined>;
  // Set where the app signs the engine's accounts in.
  signIn?: () => void;
  remove: () => Promise<string | undefined>;
}) {
  const t = useT();
  const format = useFormat();
  const [label, setLabel] = useState<string>();
  const [removing, setRemoving] = useState(false);
  // Why the daemon refused the new name.
  const [refusal, setRefusal] = useState<string>();
  const state =
    account.state === "resting" && account.restUntil
      ? t("aiAccounts.resting", {
          time: format.time(account.restUntil, {
            hour: "2-digit",
            minute: "2-digit",
            hourCycle: "h23",
          }),
        })
      : account.state === "expired"
        ? t("aiAccounts.expired")
        : account.state === "missing"
          ? t("aiAccounts.missing")
          : t("aiAccounts.ready");
  return (
    <li className="flex flex-wrap items-center gap-2 rounded-md border px-3 py-2">
      {label === undefined ? (
        <span className="font-medium">{account.label}</span>
      ) : (
        <form
          className="flex gap-2"
          onSubmit={(event) => {
            event.preventDefault();
            void rename(label).then((refused) => {
              setRefusal(refused);
              if (refused === undefined) setLabel(undefined);
            });
          }}
        >
          <Input
            aria-label={t("aiAccounts.label")}
            value={label}
            maxLength={128}
            onChange={(event) => setLabel(event.target.value)}
          />
          <Button
            type="submit"
            size="sm"
            disabled={busy || label.trim() === ""}
          >
            {t("aiAccounts.save")}
          </Button>
          {refusal && (
            <span role="alert" className="text-sm text-destructive">
              {refusal}
            </span>
          )}
        </form>
      )}
      <span className="text-sm text-muted-foreground">
        {account.kind === "apiKey"
          ? t("aiAccounts.apiKey")
          : t("aiAccounts.subscription")}
        {" · "}
        {state}
      </span>
      <span className="ml-auto flex gap-1">
        <Button variant="ghost" size="sm" disabled={busy || first} onClick={up}>
          {t("aiAccounts.up")}
        </Button>
        <Button
          variant="ghost"
          size="sm"
          disabled={busy || last}
          onClick={down}
        >
          {t("aiAccounts.down")}
        </Button>
        <Button
          variant="ghost"
          size="sm"
          onClick={() => setLabel(account.label)}
        >
          {t("aiAccounts.rename")}
        </Button>
        {signIn &&
          (account.state === "expired" || account.state === "missing") && (
            <Button variant="outline" size="sm" onClick={signIn}>
              {account.state === "missing"
                ? t("claude.signIn")
                : t("aiAccounts.signInAgain")}
            </Button>
          )}
        {account.id !== "default" &&
          (removing ? (
            <>
              <span className="text-sm">{t("aiAccounts.removeWarning")}</span>
              <Button
                variant="destructive"
                size="sm"
                disabled={busy}
                onClick={() => void remove()}
              >
                {t("aiAccounts.confirmRemove")}
              </Button>
              <Button
                variant="ghost"
                size="sm"
                onClick={() => setRemoving(false)}
              >
                {t("aiAccounts.cancel")}
              </Button>
            </>
          ) : (
            <Button variant="ghost" size="sm" onClick={() => setRemoving(true)}>
              {t("aiAccounts.remove")}
            </Button>
          ))}
      </span>
    </li>
  );
}

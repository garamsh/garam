import { Button } from "@garam/design/ui/button";
import { type ReactNode, useEffect, useState } from "react";

import { Disclosure } from "./Disclosure";
import { translate, useT } from "./i18n";
import { message } from "./message";
import type { Word } from "./messages.en";
import {
  AdmitOutcome,
  type Core,
  type DaemonAdmit,
  type DaemonStart,
  StartOutcome,
} from "./place";

type Say = (word: Word, values?: Record<string, string | number>) => string;

const english: Say = (word, values) => translate("en", word, values);

const START = "sudo systemctl start garam-bot-daemon.service";

// What every screen of a daemon that answers no list takes.
interface Again {
  detail: string;
  retry: () => void;
  busy: boolean;
}

// The daemon's socket does not answer.
export function ServiceDown({ core, detail, retry }: Again & { core: Core }) {
  const t = useT();
  const [starting, setStarting] = useState(false);
  const [start, setStart] = useState<DaemonStart>();
  const [failure, setFailure] = useState<string>();
  const ask = () => {
    setStarting(true);
    setStart(undefined);
    setFailure(undefined);
    core
      .startService()
      .then(
        (answer) => {
          setStart(answer);
          if (answer.outcome === "started") retry();
        },
        (error: unknown) => setFailure(message(error)),
      )
      .finally(() => setStarting(false));
  };
  const reason = failure ?? (start && whyNot(start, t));
  return (
    <Screen title={t("place.downTitle")} body={t("place.downBody")}>
      <div className="flex flex-wrap items-center gap-2">
        <Button onClick={ask} disabled={starting}>
          {starting ? t("place.starting") : t("place.start")}
        </Button>
        <Disclosure label={t("place.whatHappened")}>{detail}</Disclosure>
      </div>
      <p className="text-xs text-muted-foreground">{t("place.asksPassword")}</p>
      {reason && (
        <div className="flex flex-col gap-2">
          <p role="alert" className="text-sm text-danger">
            {t("place.startFromTerminal", { reason })}
          </p>
          <Command core={core} text={START} />
        </div>
      )}
    </Screen>
  );
}

// Why nothing started, absent for a start that worked.
export function whyNot(
  { outcome, detail }: DaemonStart,
  t: Say = english,
): string | undefined {
  switch (outcome) {
    case StartOutcome.Started:
      return undefined;
    case StartOutcome.NoPkexec:
      return t("place.noPkexec");
    case StartOutcome.Refused:
      return t("place.refused");
    case StartOutcome.StartFailed:
      return t("place.startFailed", { detail: detail.replace(/\.$/, "") });
    default:
      // Go's zero value, which the core never answers.
      return outcome satisfies StartOutcome.$zero;
  }
}

// The daemon does not admit this account. The app asks once to allow
// it, then reads the place again; a refusal or a failure is shown with
// a retry, and the app does not ask again on its own.
export function NotAdmitted({
  core,
  user,
  detail,
  retry,
  asked,
}: Again & { core: Core; user: string; asked: { current: boolean } }) {
  const t = useT();
  const [allowing, setAllowing] = useState(false);
  const [admit, setAdmit] = useState<DaemonAdmit>();
  const [failure, setFailure] = useState<string>();
  const allow = () => {
    setAllowing(true);
    setAdmit(undefined);
    setFailure(undefined);
    core
      .admit()
      .then(
        (answer) => {
          setAdmit(answer);
          if (answer.outcome === "admitted") retry();
        },
        (error: unknown) => setFailure(message(error)),
      )
      .finally(() => setAllowing(false));
  };
  useEffect(() => {
    if (asked.current) return;
    asked.current = true;
    allow();
    // The ask is the page's, once for the run: a later render, or a
    // screen the person returns to, does not ask again.
  }, [asked, allow]);
  const reason = failure ?? (admit && whyNotAllowed(admit, t));
  return (
    <Screen
      title={t("place.notAdmittedTitle")}
      body={t("place.notAdmittedBody", { user })}
    >
      <div className="flex flex-wrap items-center gap-2">
        <Button onClick={allow} disabled={allowing}>
          {allowing
            ? t("place.allowing")
            : reason
              ? t("place.tryAgain")
              : t("place.allow")}
        </Button>
        <Disclosure label="What happened?">{detail}</Disclosure>
      </div>
      <p className="text-xs text-muted-foreground">
        Asks for your password once.
      </p>
      {reason && (
        <p role="alert" className="text-sm text-danger">
          {reason}
        </p>
      )}
    </Screen>
  );
}

// Why the account was not allowed, absent for an admit that worked.
function whyNotAllowed(
  { outcome, detail }: DaemonAdmit,
  t: Say,
): string | undefined {
  switch (outcome) {
    case AdmitOutcome.Admitted:
      return undefined;
    case AdmitOutcome.AdmitNoPkexec:
      return t("place.noPkexec");
    case AdmitOutcome.AdmitRefused:
      return t("place.refused");
    case AdmitOutcome.AdmitFailed:
      return t("place.allowFailed", { detail: detail.replace(/\.$/, "") });
    default:
      // Go's zero value, which the core never answers.
      return outcome satisfies AdmitOutcome.$zero;
  }
}

// The daemon serves no release of its API that the app reads.
export function Unsupported({
  daemonOlder,
  detail,
  retry,
  busy,
}: Again & { daemonOlder: boolean }) {
  const t = useT();
  const pack = daemonOlder ? "garam-bot-daemon" : "garam-desktop";
  // The package name is set in code, so the sentence is cut where it
  // stands in the language's word order.
  const [before, after] = t(
    daemonOlder ? "place.installDaemon" : "place.installApp",
    { package: "{package}" },
  ).split("{package}");
  return (
    <Screen
      title={t(
        daemonOlder ? "place.updateDaemonTitle" : "place.updateAppTitle",
      )}
      body={t(daemonOlder ? "place.daemonOlder" : "place.appOlder")}
    >
      <p className="text-sm">
        {before}
        <code className="font-mono">{pack}</code>
        {after}
      </p>
      <CheckAgain retry={retry} busy={busy} detail={detail} />
    </Screen>
  );
}

function Screen({
  title,
  body,
  children,
}: {
  title: string;
  body: string;
  children: ReactNode;
}) {
  return (
    <div className="flex flex-col items-start gap-4 pt-8">
      <div className="flex flex-col gap-2">
        <h1 className="text-2xl font-bold tracking-tight">{title}</h1>
        <p className="text-sm text-muted-foreground">{body}</p>
      </div>
      {children}
    </div>
  );
}

function CheckAgain({ retry, busy, detail }: Again) {
  const t = useT();
  return (
    <div className="flex flex-wrap items-center gap-2">
      <Button onClick={retry} disabled={busy}>
        {busy ? t("place.checking") : t("place.checkAgain")}
      </Button>
      <Disclosure label={t("place.details")}>{detail}</Disclosure>
    </div>
  );
}

function Command({ core, text }: { core: Core; text: string }) {
  const t = useT();
  const [label, setLabel] = useState<Word>("place.copy");
  return (
    <div className="flex w-full items-start gap-2 rounded-xl border bg-muted p-3">
      <pre className="min-w-0 flex-1 font-mono text-xs break-all whitespace-pre-wrap">
        {text}
      </pre>
      <Button
        variant="outline"
        size="sm"
        onClick={() =>
          void core.copy(text).then(
            () => setLabel("place.copied"),
            () => setLabel("place.copyFailed"),
          )
        }
      >
        {t(label)}
      </Button>
    </div>
  );
}

import { Button } from "@garam/design/ui/button";
import { createContext, type ReactNode, useEffect, useState } from "react";

import { Disclosure } from "../components/Disclosure";
import { useT } from "../i18n";
import { HELP, HelpLink } from "../lib/help";
import { message } from "../lib/message";
import { usePlatform } from "../lib/platform";
import { SetupBots } from "../linux/SetupBots";
import type { Word } from "../messages.en";
import {
  AdmitOutcome,
  type Core,
  type DaemonAdmit,
  type DaemonStart,
  type ListingState,
  StartOutcome,
} from "../core/place";
import type { Say } from "../bots/state";

const START = "systemctl --user enable --now garam-bot-daemon.service";

// How the window last found the PC's daemon, absent before its first
// answer. A screen that reads the daemon reads it again when this
// changes, so one that failed while the service was off recovers when
// it runs.
export const PlaceStateContext = createContext<ListingState | undefined>(
  undefined,
);

// What every screen of a daemon that answers no list takes.
interface Again {
  detail: string;
  retry: () => void;
  busy: boolean;
}

// The daemon's socket does not answer: the service the install turned
// on is off, and the screen offers turning it back on, in plain words
// alone. Starting it needs no password: it is the person's own
// service. Where an earlier install's system service left its state,
// the core starts nothing and the person chooses first whether to move
// that state, which asks for an administrator's password, or to start
// without it.
export function ServiceDown({
  core,
  retry,
  first,
}: Again & {
  core: Core;
  // The service has not run on this PC yet, so it is turned on, not
  // back on (the UI review's D2).
  first?: boolean;
}) {
  const t = useT();
  const [starting, setStarting] = useState(false);
  const [start, setStart] = useState<DaemonStart>();
  const [failure, setFailure] = useState<string>();
  const [found, setFound] = useState(false);
  const { botsApart } = usePlatform();
  const ask = (run: () => Promise<DaemonStart>) => () => {
    setStarting(true);
    setStart(undefined);
    setFailure(undefined);
    run()
      .then(
        (answer) => {
          if (answer.outcome === StartOutcome.SystemStateFound) {
            setFound(true);
            return;
          }
          setStart(answer);
          if (answer.outcome === StartOutcome.Started) retry();
        },
        (error: unknown) => setFailure(message(error)),
      )
      .finally(() => setStarting(false));
  };
  const reason = failure ?? (start && whyNot(start, t));
  // No service of this PC's is turned on where bots work apart: what
  // that space does stands here, with its own way to start it.
  if (botsApart && core.linux) return <SetupBots port={core.linux} />;
  if (found)
    return (
      <Screen title={t("place.downTitle")} body={t("place.systemStateBody")}>
        <div className="flex flex-wrap items-center gap-2">
          <Button onClick={ask(core.moveSystemState)} disabled={starting}>
            {starting ? t("place.starting") : t("place.moveSystemState")}
          </Button>
          <Button
            variant="outline"
            onClick={ask(core.startLeavingSystemState)}
            disabled={starting}
          >
            {t("place.leaveSystemState")}
          </Button>
        </div>
        <p className="text-xs text-muted-foreground">
          {t("place.moveAsksPassword")}
        </p>
        {reason && (
          <div className="flex flex-col items-start gap-2">
            <p role="alert" className="text-sm text-danger">
              {reason}
            </p>
            <HelpLink place={HELP.contact} />
          </div>
        )}
      </Screen>
    );
  return (
    <Screen
      title={first ? t("place.firstTitle") : t("place.downTitle")}
      body={first ? t("place.firstBody") : t("place.downBody")}
    >
      <Button onClick={ask(core.startService)} disabled={starting}>
        {starting
          ? t("place.starting")
          : first
            ? t("place.turnOn")
            : t("place.start")}
      </Button>
      {reason && (
        <div className="flex flex-col gap-2">
          <p role="alert" className="text-sm text-danger">
            {t("place.startFromTerminal", { reason })}
          </p>
          <Command core={core} text={START} />
          <HelpLink place={HELP.contact} />
        </div>
      )}
    </Screen>
  );
}

// Why nothing started, absent for a start that worked.
export function whyNot(
  { outcome, detail }: DaemonStart,
  t: Say,
): string | undefined {
  switch (outcome) {
    case StartOutcome.Started:
      return undefined;
    case StartOutcome.SystemStateFound:
      return t("place.systemStateFound");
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
        <Disclosure label={t("place.whatHappened")}>{detail}</Disclosure>
      </div>
      <p className="text-xs text-muted-foreground">{t("place.passwordOnce")}</p>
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
        <h1 className="screen-title">{title}</h1>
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

import { Button } from "@garam/design/ui/button";
import { type ReactNode, useEffect, useState } from "react";

import { Disclosure } from "./Disclosure";
import { message } from "./message";
import {
  AdmitOutcome,
  type Core,
  type DaemonAdmit,
  type DaemonStart,
  StartOutcome,
} from "./place";

const START = "sudo systemctl start garam-bot-daemon.service";

// What every screen of a daemon that answers no list takes.
interface Again {
  detail: string;
  retry: () => void;
  busy: boolean;
}

// The daemon's socket does not answer.
export function ServiceDown({ core, detail, retry }: Again & { core: Core }) {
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
  const reason = failure ?? (start && whyNot(start));
  return (
    <Screen
      title="Bots on this PC aren’t running"
      body="The garam bot service on this PC stopped. Your bots elsewhere are not affected, and no work is lost: messages wait until the service is back."
    >
      <div className="flex flex-wrap items-center gap-2">
        <Button onClick={ask} disabled={starting}>
          {starting ? "Starting…" : "Start the service"}
        </Button>
        <Disclosure label="What happened?">{detail}</Disclosure>
      </div>
      <p className="text-xs text-muted-foreground">
        Asks for your password once.
      </p>
      {reason && (
        <div className="flex flex-col gap-2">
          <p role="alert" className="text-sm text-danger">
            {reason} You can start it from a terminal:
          </p>
          <Command core={core} text={START} />
        </div>
      )}
    </Screen>
  );
}

// Why nothing started, absent for a start that worked.
export function whyNot({ outcome, detail }: DaemonStart): string | undefined {
  switch (outcome) {
    case StartOutcome.Started:
      return undefined;
    case StartOutcome.NoPkexec:
      return "This PC can’t ask for your password here.";
    case StartOutcome.Refused:
      return "The password was not accepted.";
    case StartOutcome.StartFailed:
      return `The service did not start: ${detail.replace(/\.$/, "")}.`;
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
  const reason = failure ?? (admit && whyNotAllowed(admit));
  return (
    <Screen
      title="Your account can’t see this PC’s bots"
      body={`This PC’s bots are shared with the accounts its service allows. Allow ${user}, with your password.`}
    >
      <div className="flex flex-wrap items-center gap-2">
        <Button onClick={allow} disabled={allowing}>
          {allowing ? "Allowing…" : reason ? "Try again" : "Allow this account"}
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
function whyNotAllowed({ outcome, detail }: DaemonAdmit): string | undefined {
  switch (outcome) {
    case AdmitOutcome.Admitted:
      return undefined;
    case AdmitOutcome.AdmitNoPkexec:
      return "This PC can’t ask for your password here.";
    case AdmitOutcome.AdmitRefused:
      return "The password was not accepted.";
    case AdmitOutcome.AdmitFailed:
      return `The account was not allowed: ${detail.replace(/\.$/, "")}.`;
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
  return (
    <Screen
      title={
        daemonOlder
          ? "Update the garam bot service to see this PC"
          : "Update garam to see this PC"
      }
      body={
        daemonOlder
          ? "The garam bot service on this PC is too old for this app to read. Your bots keep working meanwhile."
          : "The garam bot service on this PC was updated, and this app is too old to read it. Your bots keep working meanwhile."
      }
    >
      <p className="text-sm">
        Install the newer{" "}
        <code className="font-mono">
          {daemonOlder ? "garam-bot-daemon" : "garam-desktop"}
        </code>{" "}
        package, the way you installed this one
        {daemonOlder ? ", and restart the service." : ", and open garam again."}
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
  return (
    <div className="flex flex-wrap items-center gap-2">
      <Button onClick={retry} disabled={busy}>
        {busy ? "Checking…" : "Check again"}
      </Button>
      <Disclosure label="Details">{detail}</Disclosure>
    </div>
  );
}

function Command({ core, text }: { core: Core; text: string }) {
  const [label, setLabel] = useState("Copy");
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
            () => setLabel("Copied"),
            () => setLabel("Couldn’t copy"),
          )
        }
      >
        {label}
      </Button>
    </div>
  );
}

import { Button } from "@garam/design/ui/button";
import { type ReactNode, useState } from "react";

import type { Core, DaemonStart } from "./place";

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
        (error: unknown) => setFailure(String(error)),
      )
      .finally(() => setStarting(false));
  };
  const reason = failure ?? (start && whyNot(start));
  return (
    <Screen
      title="Bots on this PC aren’t running"
      body="The garam bot service on this PC stopped. Your bots elsewhere are not affected, and no work is lost: tasks wait until the service is back."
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
function whyNot({ outcome, detail }: DaemonStart): string | undefined {
  switch (outcome) {
    case "started":
      return undefined;
    case "noPkexec":
      return "This PC can’t ask for your password here.";
    case "refused":
      return "The password was not accepted.";
    case "failed":
      return `The service did not start: ${detail.replace(/\.$/, "")}.`;
    default:
      return outcome satisfies never;
  }
}

// The daemon does not admit this account.
export function NotAdmitted({
  core,
  user,
  detail,
  retry,
  busy,
}: Again & { core: Core; user: string }) {
  return (
    <Screen
      title="Your account can’t see this PC’s bots"
      body="The garam bot service admits members of the garam-bot-users group. Add yourself, restart the service, then log out and in."
    >
      <Command
        core={core}
        text={`sudo usermod -aG garam-bot-users ${user}\nsudo systemctl restart garam-bot-daemon.service`}
      />
      <CheckAgain retry={retry} busy={busy} detail={detail} />
    </Screen>
  );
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
          ? "Update the bot service to see this PC"
          : "Update garam to see this PC"
      }
      body={
        daemonOlder
          ? "The bot service on this PC is too old for this app to read. Your bots keep working meanwhile."
          : "The bot service on this PC was updated, and this app is too old to read it. Your bots keep working meanwhile."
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

// A button that shows and hides the core's own words.
function Disclosure({ label, children }: { label: string; children: string }) {
  const [shown, setShown] = useState(false);
  return (
    <>
      <Button
        variant="ghost"
        aria-expanded={shown}
        onClick={() => setShown(!shown)}
      >
        {label}
      </Button>
      {shown && (
        <p className="w-full font-mono text-xs break-all text-muted-foreground">
          {children}
        </p>
      )}
    </>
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

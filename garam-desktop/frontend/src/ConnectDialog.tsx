import { Button } from "@garam/design/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogTitle,
} from "@garam/design/ui/dialog";
import { Input } from "@garam/design/ui/input";
import { type FormEvent, type ReactNode, useEffect, useState } from "react";

import type { Orgs, Registration } from "./account";
import { message } from "./message";
import type { Core } from "./place";
import type { PcConnection } from "./useConnection";

// The dialog that connects this PC: the choice of organization and
// name, then the progress of the registration.
export function ConnectDialog({
  core,
  connection: { at, connect, reset },
  close,
}: {
  core: Core;
  connection: PcConnection;
  close: () => void;
}) {
  return (
    <Dialog open onOpenChange={(open) => !open && close()}>
      <DialogContent className="gap-3 p-6 sm:max-w-lg" showCloseButton={false}>
        {at.step === "held" ? (
          <Progress
            place={at.place}
            registration={at.registration}
            failure={at.failure}
            again={reset}
            close={close}
          />
        ) : (
          <Form
            core={core}
            connecting={at.step === "connecting"}
            failure={at.step === "form" ? at.failure : undefined}
            connect={connect}
            close={close}
          />
        )}
      </DialogContent>
    </Dialog>
  );
}

function Heading({ title, children }: { title: string; children: ReactNode }) {
  return (
    <>
      <DialogTitle className="text-xl font-bold">{title}</DialogTitle>
      <DialogDescription>{children}</DialogDescription>
    </>
  );
}

const REFUSALS = {
  noOrg: {
    title: "You’re not in an organization yet",
    body: "This PC is connected to an organization. Create one in garam, or ask someone to invite you, then try again.",
  },
  notAllowed: {
    title: "You can’t connect a PC",
    body: "None of your organizations lets you run bots on your own PC. Ask an owner of one to allow it, then try again.",
  },
};

function Form({
  core,
  connecting,
  failure,
  connect,
  close,
}: {
  core: Core;
  connecting: boolean;
  failure?: string;
  connect: (org: string, name: string) => void;
  close: () => void;
}) {
  const [orgs, setOrgs] = useState<Orgs>();
  const [unread, setUnread] = useState<string>();
  const [attempt, setAttempt] = useState(0);
  const [org, setOrg] = useState<string>();
  const [name, setName] = useState("");

  useEffect(() => {
    let current = true;
    setUnread(undefined);
    setOrgs(undefined);
    core.orgs().then(
      (answer) => current && setOrgs(answer),
      (error: unknown) => current && setUnread(message(error)),
    );
    // Without a host name the field stays empty, which the core reads
    // as the host name.
    core.defaultName().then(
      (host) => current && setName((typed) => typed || host),
      () => {},
    );
    return () => {
      current = false;
    };
  }, [core, attempt]);

  const again = () => setAttempt((n) => n + 1);

  if (orgs && orgs.state !== "allowed") {
    const { title, body } = REFUSALS[orgs.state];
    return (
      <>
        <Heading title={title}>{body}</Heading>
        <Buttons close={close}>
          <Button onClick={again}>Try again</Button>
        </Buttons>
      </>
    );
  }
  const chosen = org ?? orgs?.orgs[0]?.id;
  const submit = (event: FormEvent) => {
    event.preventDefault();
    if (chosen !== undefined) connect(chosen, name.trim());
  };
  return (
    <form onSubmit={submit} className="flex flex-col gap-3">
      <Heading title="Connect this PC">
        Bots you put here run on this PC and use its CPU and memory while it is
        on.
      </Heading>
      {unread ? (
        <p role="alert" className="text-xs text-danger">
          Couldn’t read your organizations: {unread}
        </p>
      ) : (
        <label className="flex flex-col gap-1.5 text-sm font-medium">
          Organization
          <select
            value={chosen ?? ""}
            onChange={(event) => setOrg(event.target.value)}
            disabled={!orgs || connecting}
            className="h-9 rounded-md border bg-background px-2 text-sm font-normal"
          >
            {!orgs && <option value="">Loading…</option>}
            {orgs?.orgs.map(({ id, name }) => (
              <option key={id} value={id}>
                {name}
              </option>
            ))}
          </select>
        </label>
      )}
      <label className="flex flex-col gap-1.5 text-sm font-medium">
        Name of this PC
        <Input
          value={name}
          onChange={(event) => setName(event.target.value)}
          disabled={connecting}
          placeholder="This PC’s host name"
          className="font-normal"
        />
      </label>
      {failure && (
        <p role="alert" className="text-xs text-danger">
          Couldn’t connect: {failure}
        </p>
      )}
      <Buttons close={close}>
        {unread ? (
          <Button type="button" onClick={again}>
            Try again
          </Button>
        ) : (
          <Button type="submit" disabled={chosen === undefined || connecting}>
            {connecting ? "Connecting…" : "Connect"}
          </Button>
        )}
      </Buttons>
    </form>
  );
}

function Buttons({
  close,
  children,
}: {
  close: () => void;
  children?: ReactNode;
}) {
  return (
    <div className="flex justify-end gap-2">
      <Button type="button" variant="outline" onClick={close}>
        Close
      </Button>
      {children}
    </div>
  );
}

// The title and sentence of each state of the registration.
function words(state: Registration["state"], place: string) {
  switch (state) {
    case "Pending":
      return [
        "Waiting for the connector",
        `${place} is created. The garam connector on this PC picks it up next.`,
      ];
    case "Claimed":
      return [
        "Registering this PC",
        `The garam connector is setting up ${place}.`,
      ];
    case "Registered":
      return ["This PC is connected", `Put a bot on ${place} from garam.`];
    case "Failed":
      return [
        "Couldn’t connect this PC",
        "Check the garam connector service on this PC, then try again.",
      ];
    case "Expired":
      return [
        "The request ran out of time",
        "Nothing on this PC picked it up. Check that the garam connector service is running, then try again.",
      ];
    case "unknown":
      return [
        "Still connecting",
        "The bot service reports a step this app does not know. Updating garam may show it.",
      ];
    default:
      return state satisfies never;
  }
}

function Progress({
  place,
  registration: { state, message: said },
  failure,
  again,
  close,
}: {
  place: string;
  registration: Registration;
  failure?: string;
  again: () => void;
  close: () => void;
}) {
  const [title, body] = words(state, place);
  const over = state === "Failed" || state === "Expired";
  return (
    <>
      <Heading title={title!}>{body}</Heading>
      {said && (
        <p className="rounded-lg bg-muted px-3.5 py-3 text-xs">{said}</p>
      )}
      {failure && (
        <p role="alert" className="text-xs text-danger">
          Couldn’t check just now: {failure}
        </p>
      )}
      <Buttons close={close}>
        {(over || failure) && <Button onClick={again}>Try again</Button>}
      </Buttons>
    </>
  );
}

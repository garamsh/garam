import { Button } from "@garam/design/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogTitle,
} from "@garam/design/ui/dialog";
import { Input } from "@garam/design/ui/input";
import { LoaderCircleIcon } from "lucide-react";
import { type FormEvent, type ReactNode, useEffect, useState } from "react";

import {
  type Orgs,
  OrgsState,
  type Registration,
  RegistrationState,
} from "./account";
import { Disclosure } from "./Disclosure";
import { message } from "./message";
import type { Core } from "./place";
import type { PcConnection } from "./useConnection";

// The dialog that connects this PC: the choice of organization and
// name, then one progress view until the registration ends.
export function ConnectDialog({
  core,
  connection: { at, connect, reset },
  close,
}: {
  core: Core;
  connection: PcConnection;
  close: () => void;
}) {
  // The name asked for, said while the place is being created.
  const [asked, setAsked] = useState("");
  const send = (org: string, name: string) => {
    setAsked(name);
    connect(org, name);
  };
  const ended =
    at.step === "held" && hasEnded(at.registration)
      ? { ...at, registration: at.registration }
      : undefined;
  const waiting =
    ended || at.step === "form"
      ? undefined
      : at.step === "held"
        ? `Setting up ${at.place} on this PC…`
        : `Creating ${asked || "this PC"} in garam…`;
  return (
    <Dialog open onOpenChange={(open) => !open && close()}>
      <DialogContent className="gap-3 p-6 sm:max-w-lg" showCloseButton={false}>
        {waiting ? (
          <Waiting
            sentence={waiting}
            failure={at.step === "held" ? at.failure : undefined}
            again={reset}
            close={close}
          />
        ) : ended ? (
          <Ended
            core={core}
            place={ended.place}
            registration={ended.registration}
            failure={ended.failure}
            again={reset}
            close={close}
          />
        ) : (
          <Form
            core={core}
            failure={at.step === "form" ? at.failure : undefined}
            connect={send}
            close={close}
          />
        )}
      </DialogContent>
    </Dialog>
  );
}

// The states that end the waiting.
type Ending = Exclude<
  Registration["state"],
  RegistrationState.RegistrationPending | RegistrationState.RegistrationClaimed
>;
type EndedRegistration = Registration & { state: Ending };

const hasEnded = (
  registration: Registration,
): registration is EndedRegistration =>
  registration.state !== RegistrationState.RegistrationPending &&
  registration.state !== RegistrationState.RegistrationClaimed;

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
    body: "A PC is connected to an organization, and you aren’t in one yet. Create one in garam, or ask someone to invite you, then try again.",
  },
  notAllowed: {
    title: "You can’t connect a PC",
    body: "None of your organizations lets you run bots on your own PC. Ask an owner of one to allow it, then try again.",
  },
};

function Form({
  core,
  failure,
  connect,
  close,
}: {
  core: Core;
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

  if (
    orgs?.state === OrgsState.OrgsNone ||
    orgs?.state === OrgsState.OrgsNotAllowed
  ) {
    const { title, body } = REFUSALS[orgs.state];
    return (
      <>
        <Heading title={title}>{body}</Heading>
        <Buttons close={close} dismiss="Cancel">
          <Button onClick={again}>Try again</Button>
        </Buttons>
      </>
    );
  }
  const chosen = org ?? orgs?.orgs?.[0]?.id;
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
      ) : orgs?.orgs?.length === 1 ? (
        <p className="flex flex-col gap-1.5 text-sm font-medium">
          Organization
          <span className="font-normal">{orgs.orgs[0]!.name}</span>
        </p>
      ) : (
        <label className="flex flex-col gap-1.5 text-sm font-medium">
          Organization
          <select
            value={chosen ?? ""}
            onChange={(event) => setOrg(event.target.value)}
            disabled={!orgs}
            className="h-9 rounded-md border bg-background px-2 text-sm font-normal"
          >
            {!orgs && <option value="">Loading…</option>}
            {orgs?.orgs?.map(({ id, name }) => (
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
          placeholder="This PC’s host name"
          className="font-normal"
        />
      </label>
      {failure && (
        <div className="flex flex-col gap-1">
          <p role="alert" className="text-sm text-danger">
            Couldn’t connect this PC. Try again.
          </p>
          <Disclosure label="Details">{failure}</Disclosure>
        </div>
      )}
      <Buttons close={close} dismiss="Cancel">
        {unread ? (
          <Button type="button" onClick={again}>
            Try again
          </Button>
        ) : (
          <Button type="submit" disabled={chosen === undefined}>
            Connect
          </Button>
        )}
      </Buttons>
    </form>
  );
}

function Buttons({
  close,
  dismiss = "Close",
  children,
}: {
  close: () => void;
  // The word of the button that closes the dialog.
  dismiss?: "Close" | "Cancel";
  children?: ReactNode;
}) {
  return (
    <div className="flex justify-end gap-2">
      <Button type="button" variant="outline" onClick={close}>
        {dismiss}
      </Button>
      {children}
    </div>
  );
}

function Waiting({
  sentence,
  failure,
  again,
  close,
}: {
  sentence: string;
  failure?: string;
  again: () => void;
  close: () => void;
}) {
  return (
    <>
      <Heading title="Connecting this PC">
        <span role="status" className="flex items-center gap-2">
          <LoaderCircleIcon
            aria-hidden
            className="size-4 shrink-0 animate-spin"
          />
          {sentence}
        </span>
      </Heading>
      {failure && (
        <p role="alert" className="text-xs text-danger">
          Couldn’t check just now: {failure}
        </p>
      )}
      <Buttons close={close}>
        {failure && <Button onClick={again}>Try again</Button>}
      </Buttons>
    </>
  );
}

// The title and sentence of each state that ends the waiting.
function words(state: Ending, place: string) {
  switch (state) {
    case RegistrationState.RegistrationRegistered:
      return ["This PC is connected", `Put a bot on ${place} from garam.`];
    case RegistrationState.RegistrationFailed:
      return [
        "Couldn’t connect this PC",
        "Check the garam bot service on this PC, then try again.",
      ];
    case RegistrationState.RegistrationExpired:
      return [
        "The request ran out of time",
        "Nothing on this PC picked it up. Check that the garam bot service is running, then try again.",
      ];
    case RegistrationState.RegistrationUnknown:
    // Go's zero value, which the daemon never answers.
    case RegistrationState.$zero:
      return [
        "Still connecting",
        "The garam bot service reports a step this app does not know. Updating garam may show it.",
      ];
    default:
      return state satisfies never;
  }
}

function Ended({
  core,
  place,
  registration: { state, message: said },
  failure,
  again,
  close,
}: {
  core: Core;
  place: string;
  registration: EndedRegistration;
  failure?: string;
  again: () => void;
  close: () => void;
}) {
  const [title, body] = words(state, place);
  const over = state === "Failed" || state === "Expired";
  const openGaram = () => void core.web().then(core.openLink);
  return (
    <>
      <Heading title={title!}>{body}</Heading>
      {said && state !== "Registered" && (
        <Disclosure label="Details">{said}</Disclosure>
      )}
      {failure && (
        <p role="alert" className="text-xs text-danger">
          Couldn’t check just now: {failure}
        </p>
      )}
      <Buttons close={close}>
        {(over || failure) && <Button onClick={again}>Try again</Button>}
        {state === "Registered" && (
          <Button onClick={openGaram}>Open garam</Button>
        )}
      </Buttons>
    </>
  );
}

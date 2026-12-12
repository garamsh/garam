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
import { useT } from "./i18n";
import type { Word } from "./messages.en";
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
  const t = useT();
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
        ? t("connect.settingUp", { place: at.place })
        : t("connect.creating", { name: asked || t("connect.thisPc") });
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
  [OrgsState.OrgsNone]: {
    title: "connect.noOrgTitle",
    body: "connect.noOrgBody",
  },
  [OrgsState.OrgsNotAllowed]: {
    title: "connect.notAllowedTitle",
    body: "connect.notAllowedBody",
  },
} as const;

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
  const t = useT();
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
      (error: unknown) => current && setUnread(message(error, t)),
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
        <Heading title={t(title)}>{t(body)}</Heading>
        <Buttons close={close} dismiss="cancel">
          <Button onClick={again}>{t("connect.tryAgain")}</Button>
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
      <Heading title={t("connect.title")}>{t("connect.about")}</Heading>
      {unread ? (
        <p role="alert" className="text-xs text-danger">
          {t("connect.orgsFailed", { reason: unread })}
        </p>
      ) : orgs?.orgs?.length === 1 ? (
        <p className="flex flex-col gap-1.5 text-sm font-medium">
          {t("connect.organization")}
          <span className="font-normal">{orgs.orgs[0]!.name}</span>
        </p>
      ) : (
        <label className="flex flex-col gap-1.5 text-sm font-medium">
          {t("connect.organization")}
          <select
            value={chosen ?? ""}
            onChange={(event) => setOrg(event.target.value)}
            disabled={!orgs}
            className="h-9 rounded-md border bg-background px-2 text-sm font-normal"
          >
            {!orgs && <option value="">{t("connect.loading")}</option>}
            {orgs?.orgs?.map(({ id, name }) => (
              <option key={id} value={id}>
                {name}
              </option>
            ))}
          </select>
        </label>
      )}
      <label className="flex flex-col gap-1.5 text-sm font-medium">
        {t("connect.name")}
        <Input
          value={name}
          onChange={(event) => setName(event.target.value)}
          placeholder={t("connect.namePlaceholder")}
          className="font-normal"
        />
      </label>
      {failure && (
        <div className="flex flex-col gap-1">
          <p role="alert" className="text-sm text-danger">
            {t("connect.failed")}
          </p>
          <Disclosure label={t("connect.details")}>{failure}</Disclosure>
        </div>
      )}
      <Buttons close={close} dismiss="cancel">
        {unread ? (
          <Button type="button" onClick={again}>
            {t("connect.tryAgain")}
          </Button>
        ) : (
          <Button type="submit" disabled={chosen === undefined}>
            {t("connect.connect")}
          </Button>
        )}
      </Buttons>
    </form>
  );
}

function Buttons({
  close,
  dismiss = "close",
  children,
}: {
  close: () => void;
  // The word of the button that closes the dialog.
  dismiss?: "close" | "cancel";
  children?: ReactNode;
}) {
  const t = useT();
  return (
    <div className="flex justify-end gap-2">
      <Button type="button" variant="outline" onClick={close}>
        {t(dismiss === "close" ? "connect.close" : "connect.cancel")}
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
  const t = useT();
  return (
    <>
      <Heading title={t("connect.connecting")}>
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
          {t("connect.checkFailed", { reason: failure })}
        </p>
      )}
      <Buttons close={close}>
        {failure && <Button onClick={again}>{t("connect.tryAgain")}</Button>}
      </Buttons>
    </>
  );
}

// The title and sentence of each state that ends the waiting.
function words(
  state: Ending,
  place: string,
  t: (word: Word, values?: Record<string, string>) => string,
) {
  switch (state) {
    case RegistrationState.RegistrationRegistered:
      return [
        t("connect.connectedTitle"),
        t("connect.connectedBody", { place }),
      ];
    case RegistrationState.RegistrationFailed:
      return [t("connect.failedTitle"), t("connect.failedBody")];
    case RegistrationState.RegistrationExpired:
      return [t("connect.expiredTitle"), t("connect.expiredBody")];
    case RegistrationState.RegistrationUnknown:
    // Go's zero value, which the daemon never answers.
    case RegistrationState.$zero:
      return [t("connect.unknownTitle"), t("connect.unknownBody")];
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
  const t = useT();
  const [title, body] = words(state, place, t);
  const over = state === "Failed" || state === "Expired";
  const openGaram = () => void core.web().then(core.openLink);
  return (
    <>
      <Heading title={title!}>{body}</Heading>
      {said && state !== "Registered" && (
        <Disclosure label={t("connect.details")}>{said}</Disclosure>
      )}
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {t("connect.checkFailed", { reason: failure })}
        </p>
      )}
      <Buttons close={close}>
        {(over || failure) && (
          <Button onClick={again}>{t("connect.tryAgain")}</Button>
        )}
        {state === "Registered" && (
          <Button onClick={openGaram}>{t("connect.openGaram")}</Button>
        )}
      </Buttons>
    </>
  );
}

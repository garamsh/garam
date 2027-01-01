import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogTitle,
} from "@garam/design/ui/alert-dialog";
import { Button } from "@garam/design/ui/button";
import { useState } from "react";

import { useT } from "../i18n";
import { message } from "../lib/message";
import type { Core } from "../core/place";
import {
  type Registration,
  RegistrationState,
  WithheldKind,
} from "../core/registeredBots";

export const stateWord = (state: RegistrationState) =>
  state === RegistrationState.StateRequested
    ? "orgBots.state.requested"
    : state === RegistrationState.StateActive
      ? "orgBots.state.active"
      : "orgBots.state.ended";

// One registration: where it stands, and what its owner can do with
// it.
export function RegistrationCard({
  core,
  org,
  registration: r,
  here,
  changed,
}: {
  core: Core;
  org: { id: string; name: string };
  registration: Registration;
  // Whether this PC holds the bot, which is what its isolation is of.
  here: boolean;
  changed: () => void;
}) {
  const t = useT();
  const [asking, setAsking] = useState(false);
  const [failure, setFailure] = useState<string>();
  const [working, setWorking] = useState(false);
  const end = () => {
    setWorking(true);
    setFailure(undefined);
    core.endRegistered(r.id).then(
      () => {
        setWorking(false);
        setAsking(false);
        changed();
      },
      (error: unknown) => {
        setFailure(t("orgBots.endFailed", { reason: message(error, t) }));
        setWorking(false);
      },
    );
  };
  const seen = () => {
    setFailure(undefined);
    core
      .seenWithheld(r.id, r.withheld ?? [])
      .then(changed, (error: unknown) => setFailure(message(error, t)));
  };
  return (
    <section className="flex flex-col gap-2">
      {!!r.withheld?.length && (
        <div
          role="status"
          className="flex flex-col items-start gap-2 rounded-md border p-3 text-sm"
        >
          <p>{t("orgBots.withheld")}</p>
          <ul className="text-muted-foreground">
            {r.withheld.map((one) => (
              <li key={`${one.kind}/${one.id}`}>
                {t(
                  one.kind === WithheldKind.GivenSecret
                    ? "orgBots.withheld.secret"
                    : "orgBots.withheld.connector",
                  { name: one.name },
                )}
              </li>
            ))}
          </ul>
          <Button variant="outline" size="sm" onClick={seen}>
            {t("orgBots.withheld.seen")}
          </Button>
        </div>
      )}
      {r.state === RegistrationState.StateRequested && (
        <>
          <p className="text-sm">
            {t("orgBots.requested", { organization: org.name, name: r.name })}
          </p>
          <Button
            variant="outline"
            size="sm"
            className="self-start"
            disabled={working}
            onClick={end}
          >
            {t("orgBots.cancelRequest")}
          </Button>
        </>
      )}
      {r.state === RegistrationState.StateActive && (
        <>
          {here && (
            <dl className="grid grid-cols-[6rem_1fr] gap-y-1 text-sm">
              <dt className="text-muted-foreground">
                {t("orgBots.isolation")}
              </dt>
              <dd>
                {r.isolation === "isolated"
                  ? t("orgBots.isolated")
                  : t("orgBots.onThisPc")}
              </dd>
            </dl>
          )}
          <Button
            variant="outline"
            size="sm"
            className="self-start"
            onClick={() => setAsking(true)}
          >
            {t("orgBots.end")}
          </Button>
        </>
      )}
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {failure}
        </p>
      )}
      {asking && (
        <AlertDialog
          open
          onOpenChange={(open) => !open && !working && setAsking(false)}
        >
          <AlertDialogContent className="gap-3 p-6 data-[size=default]:max-w-lg data-[size=default]:sm:max-w-lg">
            <AlertDialogTitle className="text-xl font-bold">
              {t("orgBots.endAsk", { name: r.name })}
            </AlertDialogTitle>
            <AlertDialogDescription>
              {t("orgBots.endBody", { name: r.name, organization: org.name })}
            </AlertDialogDescription>
            <div className="flex justify-end gap-2">
              <AlertDialogCancel disabled={working}>
                {t("orgBots.cancel")}
              </AlertDialogCancel>
              <Button disabled={working} onClick={end}>
                {t("orgBots.endConfirm")}
              </Button>
            </div>
          </AlertDialogContent>
        </AlertDialog>
      )}
    </section>
  );
}

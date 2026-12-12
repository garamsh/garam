import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogTitle,
} from "@garam/design/ui/alert-dialog";
import { Button } from "@garam/design/ui/button";
import { useState } from "react";

import { SELECT } from "./Groups";
import { Kind } from "./hub";
import { useT } from "./i18n";
import { message } from "./message";
import type { Joined } from "./organization";
import type { Core } from "./place";
import { usePolled } from "./usePolled";

// What this PC is to the organization: the bot that answers for it, the
// other bots it shows, and leaving.
export function OrgHere({
  core,
  org,
  owner,
  changed,
}: {
  core: Core;
  org: Joined;
  // Whose the bots are: the signed-in person, shown beside each
  // registered bot.
  owner: string;
  // Called once the core has changed what the organization keeps.
  changed: () => void;
}) {
  const t = useT();
  const bots = (usePolled(core.participants).data ?? []).filter(
    (one) => one.kind === Kind.KindBot,
  );
  const [failure, setFailure] = useState<string>();
  const [leaving, setLeaving] = useState(false);
  const [leavingMembership, setLeavingMembership] = useState(false);
  // True while the platform call and the forget on this PC run, so the
  // confirmation cannot be sent twice.
  const [pending, setPending] = useState(false);
  // True once the platform has accepted the leave; only this PC is left
  // to forget it, which "Leave {name}" does.
  const [left, setLeft] = useState(false);

  const leaveMembership = async () => {
    setPending(true);
    try {
      if (!left) {
        await core.leaveMembership(org.id);
        setLeft(true);
      }
    } catch (error) {
      setPending(false);
      setLeavingMembership(false);
      setFailure(
        t("here.leaveMembershipFailed", {
          name: org.name,
          reason: message(error),
        }),
      );
      return;
    }
    try {
      await core.leaveOrganization(org.id);
    } catch (error) {
      setPending(false);
      setLeavingMembership(false);
      setFailure(
        t("here.leftNotForgotten", { name: org.name, reason: message(error) }),
      );
      return;
    }
    setPending(false);
    setLeavingMembership(false);
    setFailure(undefined);
    changed();
  };
  const registered = org.registered ?? [];

  const change = (change: Promise<unknown>) =>
    change.then(
      () => {
        setFailure(undefined);
        changed();
      },
      (error) => setFailure(message(error)),
    );

  return (
    <section aria-label={t("here.title")} className="flex flex-col gap-4">
      <h1 className="pt-2 text-2xl font-bold tracking-tight">
        {t("here.title")}
      </h1>
      {bots.length === 0 ? (
        <p className="text-sm text-muted-foreground">{t("here.noBot")}</p>
      ) : (
        <>
          <label className="flex flex-col gap-1.5 text-sm font-medium">
            {t("here.mainBot")}
            <select
              value={org.representative}
              onChange={(event) =>
                void change(core.setRepresentative(org.id, event.target.value))
              }
              className={SELECT}
            >
              {bots.map(({ id, name }) => (
                <option key={id} value={id}>
                  {name}
                </option>
              ))}
            </select>
          </label>
          <fieldset className="flex flex-col gap-1.5">
            <legend className="text-sm font-medium">{t("here.shown")}</legend>
            <div className="flex flex-wrap gap-x-4 gap-y-2">
              {bots
                .filter(({ id }) => id !== org.representative)
                .map(({ id, name }) => (
                  <label key={id} className="flex items-center gap-2 text-sm">
                    <input
                      type="checkbox"
                      checked={registered.includes(id)}
                      onChange={(event) =>
                        void change(
                          core.setRegistered(
                            org.id,
                            event.target.checked
                              ? [...registered, id]
                              : registered.filter((one) => one !== id),
                          ),
                        )
                      }
                      className="size-4 accent-primary"
                    />
                    {name}
                    {registered.includes(id) && (
                      <span className="text-xs text-muted-foreground">
                        {t("here.ownedBy", {
                          owner: owner || t("botOrganizations.you"),
                        })}
                      </span>
                    )}
                  </label>
                ))}
            </div>
          </fieldset>
        </>
      )}
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {failure}
        </p>
      )}
      <div className="flex flex-wrap gap-2">
        <Button variant="outline" size="sm" onClick={() => setLeaving(true)}>
          {t("here.leaveOrg", { name: org.name })}
        </Button>
        {!left && (
          <Button
            variant="outline"
            size="sm"
            onClick={() => setLeavingMembership(true)}
          >
            {t("here.leaveMembership", { name: org.name })}
          </Button>
        )}
      </div>
      {leavingMembership && (
        <AlertDialog
          open
          onOpenChange={(open) =>
            !open && !pending && setLeavingMembership(false)
          }
        >
          <AlertDialogContent className="gap-3 p-6 data-[size=default]:max-w-lg data-[size=default]:sm:max-w-lg">
            <AlertDialogTitle className="text-xl font-bold">
              {t("here.leaveMembershipAsk", { name: org.name })}
            </AlertDialogTitle>
            <AlertDialogDescription>
              {t("here.leaveMembershipLoses", { name: org.name })}
            </AlertDialogDescription>
            <div className="flex justify-end gap-2">
              <AlertDialogCancel>{t("here.cancel")}</AlertDialogCancel>
              <Button
                variant="destructive"
                disabled={pending}
                onClick={() => void leaveMembership()}
              >
                {t("here.leaveMembershipConfirm")}
              </Button>
            </div>
          </AlertDialogContent>
        </AlertDialog>
      )}
      {leaving && (
        <AlertDialog open onOpenChange={(open) => !open && setLeaving(false)}>
          <AlertDialogContent className="gap-3 p-6 data-[size=default]:max-w-lg data-[size=default]:sm:max-w-lg">
            <AlertDialogTitle className="text-xl font-bold">
              {t("here.leaveAsk", { name: org.name })}
            </AlertDialogTitle>
            <AlertDialogDescription>
              {t("here.leaveStays")}
            </AlertDialogDescription>
            <div className="flex justify-end gap-2">
              <AlertDialogCancel>{t("here.cancel")}</AlertDialogCancel>
              <Button
                variant="destructive"
                onClick={() => {
                  setLeaving(false);
                  void change(core.leaveOrganization(org.id));
                }}
              >
                {t("here.leave")}
              </Button>
            </div>
          </AlertDialogContent>
        </AlertDialog>
      )}
    </section>
  );
}

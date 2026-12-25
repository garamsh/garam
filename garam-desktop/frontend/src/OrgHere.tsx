import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogTitle,
} from "@garam/design/ui/alert-dialog";
import {
  SettingsFailure,
  SettingsGroup,
  SettingsRow,
  SettingsSection,
} from "@garam/design/settings/frame";
import { Button } from "@garam/design/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@garam/design/ui/dropdown-menu";
import { EllipsisIcon } from "lucide-react";
import { useState } from "react";

import { useT } from "./i18n";
import { InSettings } from "./InSettings";
import { message } from "./message";
import type { Joined } from "./organization";
import type { Core } from "./place";

// What this PC is to the organization: leaving it.
export function OrgHere({
  core,
  org,
  changed,
  inSettings = false,
}: {
  core: Core;
  org: Joined;
  // Called once the core has changed what the organization keeps.
  changed: () => void;
  // Drawn as the settings draw theirs: a named box of one row.
  inSettings?: boolean;
}) {
  const t = useT();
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
  const change = (change: Promise<unknown>) =>
    change.then(
      () => {
        setFailure(undefined);
        changed();
      },
      (error) => setFailure(message(error)),
    );

  const buttons = (
    <>
      {!left && (
        <Button
          variant={inSettings ? "outline" : "destructive"}
          size="sm"
          onClick={() => setLeavingMembership(true)}
        >
          {t("here.leaveMembership", { name: org.name })}
        </Button>
      )}
      <DropdownMenu>
        <DropdownMenuTrigger asChild>
          <Button
            variant="outline"
            size="icon-sm"
            aria-label={t("here.more", { name: org.name })}
          >
            <EllipsisIcon aria-hidden />
          </Button>
        </DropdownMenuTrigger>
        <DropdownMenuContent align="start" className="w-max">
          <DropdownMenuItem onSelect={() => setLeaving(true)}>
            {t("here.leaveOrg")}
          </DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>
    </>
  );
  const dialogs = (
    <>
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
    </>
  );
  if (inSettings) {
    return (
      <InSettings>
        <SettingsSection title={t("here.section")}>
          {failure && <SettingsFailure>{failure}</SettingsFailure>}
          <SettingsGroup>
            <SettingsRow id="leave" title={org.name} detail={t("here.line")}>
              <div className="flex items-center gap-2">{buttons}</div>
            </SettingsRow>
          </SettingsGroup>
        </SettingsSection>
        {dialogs}
      </InSettings>
    );
  }
  return (
    <section
      aria-label={t("here.title")}
      className="flex shrink-0 flex-col rounded-xl border border-destructive/40 bg-card"
    >
      <h2 className="border-b border-destructive/40 px-4 py-3 text-base font-semibold text-danger">
        {t("here.title")}
      </h2>
      {failure && (
        <p role="alert" className="px-4 pt-3 text-xs text-danger">
          {failure}
        </p>
      )}
      {/* Leaving is the one button; this PC forgetting the organization
          while the person stays a member waits behind ⋯. */}
      <div className="flex items-center justify-end gap-2 p-4">
        <p className="mr-auto min-w-0 text-sm">{t("here.line")}</p>
        {buttons}
      </div>
      {dialogs}
    </section>
  );
}

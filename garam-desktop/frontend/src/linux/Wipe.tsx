import {
  SettingsButton,
  SettingsGroup,
  SettingsRow,
  SettingsSection,
} from "@garam/design/settings/frame";
import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogTitle,
} from "@garam/design/ui/alert-dialog";
import { Button } from "@garam/design/ui/button";
import { useState } from "react";

import type { Holds, LinuxPort } from "../core/linux";
import { useT } from "../i18n";
import { press, useStatus } from "./useLinux";
import { sizeOf, useStuck } from "./words";

// Removing all that the bots have on this Mac, the last of Settings ›
// This computer.
export function Wipe({ port }: { port: LinuxPort }) {
  const t = useT();
  const stuck = useStuck();
  const { status, refresh } = useStatus(port);
  // What there is, read as the person asks to remove it.
  const [asking, setAsking] = useState<Holds>();
  if (!status || status.state === "notReady") return null;
  const removing = status.state === "removing";
  const remove = () => {
    setAsking(undefined);
    press(port.removeAll(), refresh);
    refresh();
  };
  return (
    <SettingsSection>
      <SettingsGroup label={t("linux.wipe")}>
        <SettingsRow
          title={t("linux.wipe")}
          detail={
            !removing ? (
              t("linux.wipeAbout")
            ) : status.stuck ? (
              <p role="alert" className="text-danger">
                {stuck(status.left ?? [])}
              </p>
            ) : (
              <p role="status">{t("linux.wiping")}</p>
            )
          }
          wrap
        >
          {status.stuck ? (
            <SettingsButton onClick={remove}>{t("linux.again")}</SettingsButton>
          ) : (
            <SettingsButton
              variant="destructive"
              disabled={removing}
              onClick={() => press(port.holds().then(setAsking))}
            >
              {t("linux.wipeOpen")}
            </SettingsButton>
          )}
        </SettingsRow>
      </SettingsGroup>
      {asking && (
        <AlertDialog open onOpenChange={() => setAsking(undefined)}>
          <AlertDialogContent className="gap-3 p-6 data-[size=default]:max-w-lg data-[size=default]:sm:max-w-lg">
            <AlertDialogTitle className="text-xl font-bold">
              {t("linux.wipeAsk")}
            </AlertDialogTitle>
            <AlertDialogDescription>
              {t("linux.wipeWarn")}
            </AlertDialogDescription>
            <dl className="flex flex-col gap-2 rounded-lg bg-muted px-3.5 py-3 text-sm">
              {(
                [
                  [t("linux.wipeWork"), asking.work],
                  [t("linux.wipeLogins"), asking.logins],
                  [t("linux.wipeSpace"), asking.system],
                ] as const
              ).map(([name, bytes]) => (
                <div key={name} className="flex justify-between gap-4">
                  <dt className="font-semibold">{name}</dt>
                  <dd className="text-muted-foreground tabular-nums">
                    {sizeOf(bytes)}
                  </dd>
                </div>
              ))}
            </dl>
            {asking.organizations > 0 && (
              <p className="text-sm">
                {t("linux.wipeOrgs", { count: asking.organizations })}
              </p>
            )}
            <p className="text-sm">{t("linux.wipeStays")}</p>
            <div className="flex justify-end gap-2">
              <AlertDialogCancel>{t("linux.cancel")}</AlertDialogCancel>
              <Button variant="destructive" onClick={remove}>
                {t("linux.wipeOpen")}
              </Button>
            </div>
          </AlertDialogContent>
        </AlertDialog>
      )}
    </SettingsSection>
  );
}

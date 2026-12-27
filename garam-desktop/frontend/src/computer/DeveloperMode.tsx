import { SettingsRow } from "@garam/design/settings/frame";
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
import {
  type Core,
  type DaemonDeveloperMode,
  type DaemonStatus,
  DeveloperOutcome,
  ListingState,
} from "../core/place";

const READS = 8;
const READ_GAP = 1000;

// Why the change was not made, absent for one that was.
function whyNot(
  { outcome, detail }: DaemonDeveloperMode,
  t: ReturnType<typeof useT>,
): string | undefined {
  switch (outcome) {
    case DeveloperOutcome.DeveloperChanged:
      return undefined;
    case DeveloperOutcome.DeveloperNoPkexec:
      return t("place.noPkexec");
    case DeveloperOutcome.DeveloperRefused:
      return t("place.refused");
    case DeveloperOutcome.DeveloperFailed:
      return t("advanced.developerFailed", {
        reason: detail.replace(/\.$/, ""),
      });
    default:
      // Go's zero value, which the core never answers.
      return outcome satisfies DeveloperOutcome.$zero;
  }
}

// Settings › This computer › Daemon › Developer mode: whether the
// PC's daemon runs the host sandbox's workspaces with no sandbox, and a
// switch that asks first, since it opens every file and address of the
// daemon's account to each bot and restarts the daemon.
export function DeveloperMode({
  known,
  on,
  core,
  read,
}: {
  // The daemon serves a release that says whether it is on.
  known: boolean;
  on: boolean;
  core: Pick<Core, "daemonStatus" | "setDeveloperMode">;
  read: (status: DaemonStatus) => void;
}) {
  const t = useT();
  const [asking, setAsking] = useState(false);
  const [working, setWorking] = useState(false);
  const [failure, setFailure] = useState<string>();

  // The unit restarts, so it is read until it answers with the state
  // asked for or the wait ends.
  const change = async () => {
    const wanted = !on;
    setWorking(true);
    setFailure(undefined);
    try {
      const why = whyNot(await core.setDeveloperMode(wanted), t);
      if (why) {
        setFailure(why);
        return;
      }
      for (let at = 0; at < READS; at++) {
        if (at > 0) await new Promise((r) => setTimeout(r, READ_GAP));
        const answer = await core.daemonStatus();
        if (answer.state !== ListingState.ListingRead) continue;
        read(answer);
        if (answer.status.developerMode === wanted) return;
        setFailure(t("advanced.developerStuck"));
        return;
      }
      setFailure(t("advanced.developerNotRead"));
    } catch (error) {
      setFailure(message(error, t));
    } finally {
      setWorking(false);
      setAsking(false);
    }
  };

  return (
    <>
      <SettingsRow
        id="developer"
        title={t("advanced.developer")}
        detail={
          <>
            <p role="status">
              {!known
                ? t("advanced.developerUnknown")
                : t(on ? "advanced.developerOn" : "advanced.developerOff")}
            </p>
            {working && !asking && (
              <p role="status">{t("advanced.developerWorking")}</p>
            )}
            {failure && (
              <p role="alert" className="text-danger">
                {failure}
              </p>
            )}
          </>
        }
        wrap
      >
        {known && (
          <Button
            variant="outline"
            disabled={working}
            onClick={() => setAsking(true)}
          >
            {t(on ? "advanced.developerTurnOff" : "advanced.developerTurnOn")}
          </Button>
        )}
      </SettingsRow>
      {asking && (
        <AlertDialog
          open
          onOpenChange={(open) => !open && !working && setAsking(false)}
        >
          <AlertDialogContent className="gap-3 p-6 data-[size=default]:max-w-lg data-[size=default]:sm:max-w-lg">
            <AlertDialogTitle className="text-xl font-bold">
              {t(on ? "advanced.developerAskOff" : "advanced.developerAskOn")}
            </AlertDialogTitle>
            <AlertDialogDescription>
              {t(on ? "advanced.developerWarnOff" : "advanced.developerWarnOn")}
            </AlertDialogDescription>
            <p className="text-sm">{t("advanced.developerRestart")}</p>
            <div className="flex justify-end gap-2">
              <AlertDialogCancel disabled={working}>
                {t("advanced.developerCancel")}
              </AlertDialogCancel>
              <Button
                variant={on ? "default" : "destructive"}
                disabled={working}
                onClick={() => void change()}
              >
                {working
                  ? t("advanced.developerWorking")
                  : t(
                      on
                        ? "advanced.developerConfirmOff"
                        : "advanced.developerConfirmOn",
                    )}
              </Button>
            </div>
          </AlertDialogContent>
        </AlertDialog>
      )}
    </>
  );
}

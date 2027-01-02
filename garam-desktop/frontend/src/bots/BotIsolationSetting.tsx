import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogTitle,
} from "@garam/design/ui/alert-dialog";
import { Button } from "@garam/design/ui/button";
import { SettingsSwitch } from "@garam/design/settings/frame";
import { useCallback, useState } from "react";

import { IsolationOff } from "./IsolationOff";
import { runsUnisolated } from "./isolation";
import { useT } from "../i18n";
import { type Core, ListingState, SwitchOutcome } from "../core/place";
import { message } from "../lib/message";
import { nameOf } from "../lib/names";
import { usePolled } from "../lib/usePolled";

type Preview = Awaited<ReturnType<Core["previewIsolationOff"]>>;

// How often the daemon is read again: the switch is moved elsewhere too.
const EVERY_MS = 5_000;

// What the daemon says of one bot's isolation: nothing where it does not
// answer, and what holds turning it off only while it is on.
type View =
  | { known: false }
  | { known: true; off: true }
  | { known: true; off: false; preview: Preview; others: string[] };

// The switch of one bot's isolation (ADR-0451). It shows what the daemon
// says it runs, never what was asked for; turning it off opens a screen
// of its own, and turning it on asks here.
export function BotIsolationSetting({
  core,
  bot,
  called,
}: {
  core: Core;
  // The bot's name on this PC, and the name it is shown by.
  bot: string;
  called: string;
}) {
  const t = useT();
  const [open, setOpen] = useState<"off" | "on">();
  const [working, setWorking] = useState(false);
  const [failure, setFailure] = useState<string>();
  const [after, setAfter] = useState(false);

  const read = useCallback(async (): Promise<View> => {
    const listing = await core.daemonStatus();
    if (listing.state !== ListingState.ListingRead) return { known: false };
    if (runsUnisolated(listing, bot)) return { known: true, off: true };
    const unisolated = listing.status.unisolated ?? [];
    const names = nameOf(unisolated.length ? await core.participants() : []);
    const preview = await core.previewIsolationOff(bot);
    return { known: true, off: false, preview, others: unisolated.map(names) };
  }, [core, bot]);
  const { data: view, failure: unread, refresh } = usePolled(read, EVERY_MS);

  const isolated = view?.known && !view.off ? view : undefined;
  const preview = isolated?.preview;
  // The choice to turn it off is still kept, so it is not said to be on.
  const kept = !!preview?.keptOff;
  const off = view?.known && view.off;
  const locked = preview ? lockedWords(preview) : undefined;
  const ownKept =
    !kept &&
    !preview?.apiKey &&
    (preview?.outcome === SwitchOutcome.SwitchReady ||
      preview?.outcome === SwitchOutcome.SwitchBusy);
  const turnOn = () => {
    setWorking(true);
    setFailure(undefined);
    setAfter(false);
    core
      .turnIsolationOn(bot)
      .then(
        (answer) => {
          if (answer.outcome !== SwitchOutcome.Switched) {
            setFailure(
              t("unisolate.onFailed", { reason: answer.detail ?? "" }),
            );
          } else {
            const left = [
              answer.loginLeft?.length ? "unisolate.loginLeft" : undefined,
              answer.workersLeft?.length ? "unisolate.workersLeft" : undefined,
            ].filter((key) => key !== undefined);
            if (left.length) {
              setFailure(
                left.map((key) => t(key, { name: called })).join(" "),
              );
            } else {
              setAfter(true);
            }
          }
          setOpen(undefined);
          refresh();
        },
        (error: unknown) => setFailure(message(error, t)),
      )
      .finally(() => setWorking(false));
  };

  return (
    <div className="flex flex-col gap-2">
      {view?.known === false && (
        <p role="status" className="text-sm">
          {t("unisolate.unknown")}
        </p>
      )}
      {view?.known && (
        <>
          <div className="flex items-center gap-3 text-sm">
            <span className="font-semibold">{t("unisolate.label")}</span>
            <SettingsSwitch
              label={t("unisolate.label")}
              checked={!off && !kept}
              disabled={
                !off &&
                !kept &&
                (!!locked || preview?.outcome === SwitchOutcome.SwitchFailed)
              }
              onChange={() => {
                setAfter(false);
                setOpen(off || kept ? "on" : "off");
              }}
            />
            <span>
              {off
                ? t("unisolate.off")
                : kept
                  ? t("unisolate.kept")
                  : t("unisolate.on")}
            </span>
          </div>
          <p className="text-xs text-muted-foreground">
            {off
              ? t("unisolate.offDetail")
              : kept
                ? t("unisolate.keptDetail")
                : locked
                  ? t(locked)
                  : t("unisolate.onDetail")}
          </p>
          {preview?.outcome === SwitchOutcome.SwitchFailed && (
            <p role="alert" className="text-xs text-danger">
              {t("unisolate.previewFailed", { reason: preview.detail ?? "" })}
            </p>
          )}
          {ownKept && (
            <p className="text-xs">
              {t("unisolate.ownKept", { name: called })}
            </p>
          )}
          {!!isolated?.others.length && (
            <p className="text-xs">
              {t("unisolate.others", {
                names: isolated.others.join(", "),
                name: called,
              })}
            </p>
          )}
        </>
      )}
      {after && (
        <p role="status" className="text-xs">
          {t("unisolate.onAfter")}
        </p>
      )}
      {(failure ?? unread) && (
        <p role="alert" className="text-xs text-danger">
          {failure ?? unread}
        </p>
      )}
      {open === "off" && (
        <IsolationOff
          core={core}
          bot={bot}
          called={called}
          close={() => {
            setOpen(undefined);
            refresh();
          }}
        />
      )}
      {open === "on" && (
        <AlertDialog
          open
          onOpenChange={(next) => !next && !working && setOpen(undefined)}
        >
          <AlertDialogContent className="gap-3 p-6 data-[size=default]:max-w-lg data-[size=default]:sm:max-w-lg">
            <AlertDialogTitle className="text-xl font-bold">
              {t("unisolate.onTitle", { name: called })}
            </AlertDialogTitle>
            <AlertDialogDescription asChild>
              <div className="flex flex-col gap-2">
                <p>{t("unisolate.onStops")}</p>
                <p>{t("unisolate.onDevices")}</p>
                <p>{t("unisolate.onKeeps", { name: called })}</p>
                <p>{t("unisolate.onSignIns")}</p>
              </div>
            </AlertDialogDescription>
            <div className="flex justify-end gap-2">
              <AlertDialogCancel disabled={working}>
                {t("ask.cancel")}
              </AlertDialogCancel>
              <Button onClick={turnOn} disabled={working}>
                {t("unisolate.onAct")}
              </Button>
            </div>
          </AlertDialogContent>
        </AlertDialog>
      )}
    </div>
  );
}

// Why the switch cannot be turned off, where it cannot.
function lockedWords(preview: Preview) {
  if (preview.outcome === SwitchOutcome.SwitchNotAllowed) {
    return preview.detail === "registered"
      ? ("unisolate.registered" as const)
      : ("unisolate.confined" as const);
  }
  return undefined;
}

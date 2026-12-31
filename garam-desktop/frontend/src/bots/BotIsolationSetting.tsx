import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogTitle,
} from "@garam/design/ui/alert-dialog";
import { Button } from "@garam/design/ui/button";
import { SettingsSwitch } from "@garam/design/settings/frame";
import { useCallback, useEffect, useState } from "react";

import { IsolationOff } from "./IsolationOff";
import { useT } from "../i18n";
import { type Core, SwitchOutcome } from "../core/place";
import { message } from "../lib/message";
import { nameOf } from "../lib/names";

type Preview = Awaited<ReturnType<Core["previewIsolationOff"]>>;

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
  const [off, setOff] = useState<boolean>();
  const [others, setOthers] = useState<string[]>([]);
  const [preview, setPreview] = useState<Preview>();
  const [open, setOpen] = useState<"off" | "on">();
  const [working, setWorking] = useState(false);
  const [failure, setFailure] = useState<string>();

  const read = useCallback(
    async (live: () => boolean) => {
      const listing = await core.daemonStatus();
      if (!live() || !listing.status) return;
      const unisolated = listing.status.unisolated?.includes(bot) ?? false;
      setOff(unisolated);
      if (unisolated) return;
      const open = (listing.status.unisolated ?? []).filter(
        (one) => one !== bot,
      );
      const names = nameOf(open.length ? await core.participants() : []);
      if (live()) setOthers(open.map(names));
      const next = await core.previewIsolationOff(bot);
      if (live()) setPreview(next);
    },
    [core, bot],
  );
  useEffect(() => {
    let live = true;
    read(() => live).catch(
      (error: unknown) => live && setFailure(message(error, t)),
    );
    return () => {
      live = false;
    };
  }, [read, t]);
  const again = () =>
    void read(() => true).catch((error: unknown) =>
      setFailure(message(error, t)),
    );

  const locked = !off && preview ? lockedWords(preview) : undefined;
  const turnOn = () => {
    setWorking(true);
    setFailure(undefined);
    core
      .turnIsolationOn(bot)
      .then(
        (answer) => {
          if (answer.loginLeft?.length) {
            setFailure(t("unisolate.loginLeft", { name: called }));
          } else if (answer.outcome !== SwitchOutcome.Switched) {
            setFailure(
              t("unisolate.onFailed", { reason: answer.detail ?? "" }),
            );
          }
          setOpen(undefined);
          again();
        },
        (error: unknown) => setFailure(message(error, t)),
      )
      .finally(() => setWorking(false));
  };

  return (
    <div className="flex flex-col gap-2">
      {off !== undefined && (
        <>
          <div className="flex items-center gap-3 text-sm">
            <span className="font-semibold">{t("unisolate.label")}</span>
            <SettingsSwitch
              label={t("unisolate.label")}
              checked={!off}
              disabled={!off && (preview === undefined || !!locked)}
              onChange={() => setOpen(off ? "on" : "off")}
            />
            <span>{off ? t("unisolate.off") : t("unisolate.on")}</span>
          </div>
          <p className="text-xs text-muted-foreground">
            {locked
              ? t(locked)
              : off
                ? t("unisolate.offDetail")
                : t("unisolate.onDetail")}
          </p>
          {!off && others.length > 0 && (
            <p className="text-xs">
              {t("unisolate.others", {
                names: others.join(", "),
                name: called,
              })}
            </p>
          )}
        </>
      )}
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {failure}
        </p>
      )}
      {open === "off" && (
        <IsolationOff
          core={core}
          bot={bot}
          called={called}
          close={() => {
            setOpen(undefined);
            again();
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
  if (preview.outcome === SwitchOutcome.SwitchNoOwnSignIn) {
    return "unisolate.noOwnSignIn" as const;
  }
  if (preview.outcome === SwitchOutcome.SwitchNotAllowed) {
    return preview.detail === "registered"
      ? ("unisolate.registered" as const)
      : ("unisolate.confined" as const);
  }
  return undefined;
}

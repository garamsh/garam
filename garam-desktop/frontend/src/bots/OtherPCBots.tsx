import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogTitle,
} from "@garam/design/ui/alert-dialog";
import { Button } from "@garam/design/ui/button";
import { useCallback, useEffect, useState } from "react";

import type { Core } from "../core/place";
import type { OtherPCBot } from "../core/registeredBots";
import { useFormat, useT } from "../i18n";
import { message } from "../lib/message";

// The bots garam holds for the owner's other PCs, each with the delete
// of that record. Nothing shows where there are none, or they cannot be
// read.
export function OtherPCBots({
  core,
}: {
  core: Pick<Core, "otherPCBots" | "deleteOtherPCBot">;
}) {
  const t = useT();
  const format = useFormat();
  const [bots, setBots] = useState<OtherPCBot[]>([]);
  const [asked, setAsked] = useState<OtherPCBot>();
  const [working, setWorking] = useState(false);
  const [failure, setFailure] = useState<string>();
  // A delete garam did not answer.
  const [unknown, setUnknown] = useState(false);
  // What could not be read again stays as it was read.
  const read = useCallback(
    () => core.otherPCBots().then(setBots, () => {}),
    [core],
  );
  useEffect(() => void read(), [read]);
  const ask = (bot: OtherPCBot) => {
    setFailure(undefined);
    setUnknown(false);
    setAsked(bot);
  };
  const confirm = (bot: OtherPCBot) => {
    setWorking(true);
    setFailure(undefined);
    core
      .deleteOtherPCBot(bot.grn)
      .then(
        (answered) => {
          setAsked(undefined);
          setUnknown(!answered);
        },
        (error: unknown) => setFailure(message(error, t)),
      )
      .then(read)
      .finally(() => setWorking(false));
  };
  if (!bots.length && !unknown) return null;
  const pc = (bot: OtherPCBot) => bot.pc || t("otherPCs.unnamed");
  return (
    <section aria-labelledby="other-pcs" className="flex flex-col gap-2">
      <h2 id="other-pcs" className="text-sm font-semibold">
        {t("otherPCs.title")}
      </h2>
      {unknown && (
        <p role="alert" className="text-sm text-danger">
          {t("otherPCs.unknown")}
        </p>
      )}
      <ul className="flex flex-col divide-y rounded-xl border">
        {bots.map((bot) => (
          <li key={bot.grn} className="flex items-center gap-3 px-3.5 py-2">
            <div className="min-w-0 flex-1">
              <p className="truncate text-sm font-semibold">{bot.name}</p>
              <p className="truncate text-xs text-muted-foreground">
                {pc(bot)} · {format.date(bot.registered)}
                {bot.on && ` · ${t("otherPCs.on")}`}
              </p>
            </div>
            <Button
              variant="outline"
              size="sm"
              aria-label={t("otherPCs.delete", { name: bot.name })}
              onClick={() => ask(bot)}
            >
              {t("bots.delete")}
            </Button>
          </li>
        ))}
      </ul>
      {asked && (
        <AlertDialog
          open
          onOpenChange={(open) => !open && !working && setAsked(undefined)}
        >
          <AlertDialogContent className="gap-3 p-6 data-[size=default]:max-w-lg data-[size=default]:sm:max-w-lg">
            <AlertDialogTitle className="text-xl font-bold">
              {t("delete.title", { name: asked.name })}
            </AlertDialogTitle>
            <AlertDialogDescription>
              {t("otherPCs.what", {
                pc: pc(asked),
                date: format.date(asked.registered),
              })}
            </AlertDialogDescription>
            {asked.on && (
              <p className="text-sm text-danger">{t("otherPCs.onNow")}</p>
            )}
            <p className="text-sm">{t("otherPCs.left")}</p>
            {failure && (
              <p role="alert" className="text-xs text-danger">
                {failure}
              </p>
            )}
            <div className="flex justify-end gap-2">
              <AlertDialogCancel disabled={working}>
                {t("ask.cancel")}
              </AlertDialogCancel>
              <Button
                variant="destructive"
                disabled={working}
                onClick={() => confirm(asked)}
              >
                {t(working ? "delete.working" : "delete.action")}
              </Button>
            </div>
          </AlertDialogContent>
        </AlertDialog>
      )}
    </section>
  );
}

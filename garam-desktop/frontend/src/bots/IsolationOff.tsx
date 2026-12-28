import { Button } from "@garam/design/ui/button";
import { Dialog, DialogContent, DialogTitle } from "@garam/design/ui/dialog";
import { type ReactNode, useCallback, useEffect, useState } from "react";

import { KeySetting } from "./KeySetting";
import { OwnSignIn } from "./OwnSignIn";
import { useT } from "../i18n";
import { type Bot, type Core, SwitchOutcome } from "../core/place";
import { message } from "../lib/message";

type Answer = Awaited<ReturnType<Core["previewIsolationOff"]>>;

// How often a task in hand, which the switch waits for, is looked at.
const TASK_EVERY = 3_000;

// The screen that turns a bot's isolation off (ADR-0451 decision 21):
// what changes and stops, the bot's own sign-in, its instructions now,
// and only then the password. It says nothing has ended that it does not
// end.
export function IsolationOff({
  core,
  bot,
  called,
  close,
}: {
  core: Core;
  bot: string;
  called: string;
  close: () => void;
}) {
  const t = useT();
  const [preview, setPreview] = useState<Answer>();
  const [webhooks, setWebhooks] = useState(0);
  const [instructions, setInstructions] = useState<string>();
  const [declared, setDeclared] = useState<Bot>();
  // Waits for the task in hand, then asks for the password.
  const [waiting, setWaiting] = useState(false);
  const [working, setWorking] = useState(false);
  const [said, setSaid] = useState<string>();

  const fail = useCallback(
    (error: unknown) => setSaid(message(error, t)),
    [t],
  );
  const look = useCallback(
    () => core.previewIsolationOff(bot).then(setPreview, fail),
    [core, bot, fail],
  );
  useEffect(() => {
    void look();
    core.readBot(bot).then((one) => {
      setInstructions(one.settings.definition.soul);
    }, fail);
    core.listBots().then((listing) => {
      setDeclared(listing.bots?.find((one) => one.name === bot));
    }, fail);
    core.automationRows().then((rows) => {
      setWebhooks(
        rows.filter(
          (row) => row.bot === bot && row.automation?.spec.webhook,
        ).length,
      );
    }, fail);
  }, [core, bot, look, fail]);

  const turnOff = useCallback(
    (stop: boolean) => {
      setWaiting(false);
      setWorking(true);
      setSaid(undefined);
      core
        .turnIsolationOff(bot, stop)
        .then((answer) => {
          const name = { name: called };
          switch (answer.outcome) {
            case SwitchOutcome.Switched:
              close();
              return;
            case SwitchOutcome.SwitchRefused:
              setSaid(t("unisolate.refused", name));
              break;
            case SwitchOutcome.SwitchNoPkexec:
              setSaid(t("unisolate.noPkexec", name));
              break;
            case SwitchOutcome.SwitchBusy:
              setWaiting(true);
              break;
            default:
              setSaid(
                t("unisolate.failed", {
                  ...name,
                  reason: answer.detail ?? "",
                }),
              );
          }
          void look();
        }, fail)
        .finally(() => setWorking(false));
    },
    [core, bot, called, close, look, fail, t],
  );

  useEffect(() => {
    if (!waiting) return;
    if (preview?.outcome === SwitchOutcome.SwitchReady) {
      turnOff(false);
      return;
    }
    const timer = setTimeout(() => void look(), TASK_EVERY);
    return () => clearTimeout(timer);
  }, [waiting, preview, look, turnOff]);

  const ready = preview?.outcome === SwitchOutcome.SwitchReady;
  const busy = preview?.outcome === SwitchOutcome.SwitchBusy;
  const signIn = preview?.outcome === SwitchOutcome.SwitchNeedsSignIn;
  return (
    <Dialog open onOpenChange={(open) => !open && !working && close()}>
      <DialogContent
        showCloseButton={false}
        aria-describedby={undefined}
        className="flex h-[calc(100%-2rem)] max-w-3xl flex-col gap-4 overflow-y-auto p-6 sm:max-w-3xl"
      >
        <div className="flex flex-wrap items-center justify-between gap-2">
          <DialogTitle className="text-xl font-bold">
            {t("unisolate.title", { name: called })}
          </DialogTitle>
          <div className="flex gap-2">
            <Button variant="outline" onClick={close} disabled={working}>
              {t("ask.cancel")}
            </Button>
            <Button
              disabled={working || waiting || !(ready || busy)}
              onClick={() => (busy ? setWaiting(true) : turnOff(false))}
            >
              {t("unisolate.act")}
            </Button>
          </div>
        </div>
        {waiting && (
          <div className="flex flex-wrap items-center gap-3">
            <p role="status" className="text-sm">
              {t("unisolate.busy", { name: called })}
            </p>
            <Button variant="outline" size="sm" onClick={() => turnOff(true)}>
              {t("unisolate.stopNow")}
            </Button>
          </div>
        )}
        {said && (
          <p role="alert" className="text-sm text-danger">
            {said}
          </p>
        )}
        <Part title={t("unisolate.changes")}>
          <p>{t("unisolate.offDetail")}</p>
          <p>{t("unisolate.onlyHere")}</p>
        </Part>
        {((preview?.stops?.length ?? 0) > 0 || webhooks > 0) && (
          <Part title={t("unisolate.stops")}>
            {!!preview?.stops?.length && (
              <p>
                {t("unisolate.seats", { names: preview.stops.join(", ") })}
              </p>
            )}
            {webhooks > 0 && (
              <p>{t("unisolate.webhooks", { count: String(webhooks) })}</p>
            )}
          </Part>
        )}
        <Part title={t("unisolate.signIn", { name: called })}>
          <p className="text-muted-foreground">
            {t("unisolate.signInWhy", { name: called })}
          </p>
          {(ready || busy) && <p>{t("unisolate.signedIn")}</p>}
          {signIn && (
            <>
              <OwnSignIn core={core} bot={bot} done={() => void look()} />
              {declared && <KeySetting core={core} bot={declared} />}
            </>
          )}
        </Part>
        {instructions && (
          <Part title={t("unisolate.instructions")}>
            <p className="rounded-lg border p-3 whitespace-pre-wrap">
              {instructions}
            </p>
          </Part>
        )}
        <Part title={t("unisolate.password")}>
          <p>{t("unisolate.passwordNote")}</p>
        </Part>
      </DialogContent>
    </Dialog>
  );
}

function Part({ title, children }: { title: string; children: ReactNode }) {
  return (
    <section className="flex flex-col gap-2 border-t pt-3 text-sm">
      <h3 className="text-xs font-semibold text-muted-foreground">{title}</h3>
      {children}
    </section>
  );
}

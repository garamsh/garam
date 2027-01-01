import { Button } from "@garam/design/ui/button";
import { Dialog, DialogContent, DialogTitle } from "@garam/design/ui/dialog";
import {
  type ReactNode,
  useCallback,
  useEffect,
  useRef,
  useState,
} from "react";

import { KeySetting } from "./KeySetting";
import { OwnSignIn } from "./OwnSignIn";
import { useFormat, useT } from "../i18n";
import { type Bot, type Core, RecordState, SwitchOutcome } from "../core/place";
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
  const format = useFormat();
  const [preview, setPreview] = useState<Answer>();
  const [webhooks, setWebhooks] = useState(0);
  const [instructions, setInstructions] = useState<string>();
  const [declared, setDeclared] = useState<Bot>();
  // Waits for the task in hand, then asks for the password.
  const [waiting, setWaiting] = useState(false);
  const [working, setWorking] = useState(false);
  const [said, setSaid] = useState<string>();
  // The instructions on the screen, which the password is asked over.
  const shown = useRef<string>(undefined);
  // A sign-in made on this screen, which giving up removes.
  const signedHere = useRef(false);

  const fail = useCallback(
    (error: unknown) => {
      setWaiting(false);
      setSaid(message(error, t));
    },
    [t],
  );
  const look = useCallback(
    () => core.previewIsolationOff(bot).then(setPreview, fail),
    [core, bot, fail],
  );
  useEffect(() => {
    void look();
    core.readBot(bot).then((one) => {
      shown.current = one.settings.definition.soul;
      setInstructions(shown.current);
    }, fail);
    core.listBots().then((listing) => {
      setDeclared(listing.bots?.find((one) => one.name === bot));
    }, fail);
    core.automationRows().then((rows) => {
      setWebhooks(
        rows.filter((row) => row.bot === bot && row.automation?.spec.webhook)
          .length,
      );
    }, fail);
  }, [core, bot, look, fail]);

  const ask = useCallback(
    async (stop: boolean) => {
      // Read again just before: a long wait may have changed them.
      const now = (await core.readBot(bot)).settings.definition.soul;
      if (now !== shown.current) {
        shown.current = now;
        setInstructions(now);
        setSaid(t("unisolate.instructionsChanged"));
        return;
      }
      const answer = await core.turnIsolationOff(bot, stop);
      const name = { name: called };
      switch (answer.outcome) {
        case SwitchOutcome.Switched:
          close();
          return;
        case SwitchOutcome.SwitchRefused:
          // The work stopped for the switch stays stopped.
          setSaid(
            stop ? t("unisolate.refusedStopped") : t("unisolate.refused", name),
          );
          break;
        case SwitchOutcome.SwitchNoPkexec:
          setSaid(t("unisolate.noPkexec", name));
          break;
        case SwitchOutcome.SwitchBusy:
          setWaiting(true);
          break;
        case SwitchOutcome.SwitchMayBeOff:
          setSaid(
            t("unisolate.mayBeOff", { ...name, reason: answer.detail ?? "" }),
          );
          break;
        default:
          setSaid(
            t("unisolate.failed", { ...name, reason: answer.detail ?? "" }),
          );
      }
      await look();
    },
    [core, bot, called, close, look, t],
  );
  const turnOff = useCallback(
    (stop: boolean) => {
      setWaiting(false);
      setWorking(true);
      setSaid(undefined);
      void ask(stop)
        .catch(fail)
        .finally(() => setWorking(false));
    },
    [ask, fail],
  );
  const cancel = () => {
    if (!signedHere.current) {
      close();
      return;
    }
    // A second press closes though the removal fails.
    signedHere.current = false;
    setWorking(true);
    core
      .dropOwnLogin(bot)
      .then(close, fail)
      .finally(() => setWorking(false));
  };

  useEffect(() => {
    if (!waiting) return;
    if (preview?.outcome === SwitchOutcome.SwitchReady) {
      turnOff(false);
      return;
    }
    // What cannot be waited out ends the waiting.
    if (preview && preview.outcome !== SwitchOutcome.SwitchBusy) {
      setWaiting(false);
      return;
    }
    const timer = setTimeout(() => void look(), TASK_EVERY);
    return () => clearTimeout(timer);
  }, [waiting, preview, look, turnOff]);

  const ready = preview?.outcome === SwitchOutcome.SwitchReady;
  const busy = preview?.outcome === SwitchOutcome.SwitchBusy;
  const signIn = preview?.outcome === SwitchOutcome.SwitchNeedsSignIn;
  return (
    <Dialog open onOpenChange={(open) => !open && !working && cancel()}>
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
            <Button variant="outline" onClick={cancel} disabled={working}>
              {t("ask.cancel")}
            </Button>
            <Button
              disabled={
                working ||
                waiting ||
                instructions === undefined ||
                !(ready || busy)
              }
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
        {preview?.outcome === SwitchOutcome.SwitchFailed && (
          <p role="alert" className="text-sm text-danger">
            {t("unisolate.previewFailed", { reason: preview.detail ?? "" })}
          </p>
        )}
        {preview?.outcome === SwitchOutcome.SwitchNotAllowed && (
          <p role="alert" className="text-sm text-danger">
            {preview.detail === "registered"
              ? t("unisolate.registered")
              : t("unisolate.confined")}
          </p>
        )}
        {said && (
          <p role="alert" className="text-sm text-danger">
            {said}
          </p>
        )}
        <Part title={t("unisolate.changes")}>
          <p>{t("unisolate.offDetail")}</p>
          <p>{t("unisolate.asYou")}</p>
          <p>{t("unisolate.onlyHere")}</p>
        </Part>
        {preview?.record && (
          <Part title={t("unisolate.recent")}>
            <p className="text-muted-foreground">{t("unisolate.recentNote")}</p>
            {preview.record === RecordState.RecordUnsupported ? (
              <p>{t("unisolate.recordUnsupported")}</p>
            ) : preview.record === RecordState.RecordFailed ? (
              <p>{t("unisolate.recordFailed")}</p>
            ) : !preview.changes?.length ? (
              <p>{t("unisolate.recordEmpty")}</p>
            ) : (
              <ul className="flex flex-col gap-1">
                {preview.changes.map((one) => (
                  <li key={`${one.at} ${one.change} ${one.fields?.join()}`}>
                    {[
                      format.dateTime(one.at, {
                        dateStyle: "medium",
                        timeStyle: "short",
                      }),
                      one.change === "created"
                        ? t("unisolate.created")
                        : one.change === "deleted"
                          ? t("unisolate.deleted")
                          : one.fields?.length
                            ? t("unisolate.changed", {
                                fields: one.fields.join(", "),
                              })
                            : t("unisolate.changedSome"),
                      one.byBot
                        ? t("unisolate.byBot", { name: one.byBot })
                        : t("unisolate.byUnknown"),
                      one.count > 1
                        ? t("unisolate.times", { count: String(one.count) })
                        : "",
                    ]
                      .filter(Boolean)
                      .join(" · ")}
                  </li>
                ))}
              </ul>
            )}
          </Part>
        )}
        {((preview?.stops?.length ?? 0) > 0 || webhooks > 0) && (
          <Part title={t("unisolate.stops")}>
            {!!preview?.stops?.length && (
              <p>{t("unisolate.seats", { names: preview.stops.join(", ") })}</p>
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
          {(ready || busy) && (
            <p>
              {preview?.apiKey
                ? t("unisolate.usesKey")
                : t("unisolate.signedIn")}
            </p>
          )}
          {signIn && (
            <>
              <OwnSignIn
                core={core}
                bot={bot}
                done={() => {
                  signedHere.current = true;
                  void look();
                }}
              />
              {declared && (
                <KeySetting
                  core={core}
                  bot={declared}
                  saved={() => void look()}
                />
              )}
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

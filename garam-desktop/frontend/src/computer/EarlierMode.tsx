import { SettingsRow } from "@garam/design/settings/frame";
import { Button } from "@garam/design/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogTitle,
} from "@garam/design/ui/dialog";
import { useCallback, useEffect, useState } from "react";

import { useT } from "../i18n";
import { useBotsHere } from "../lib/platform";
import { type Core, ListingState, SwitchOutcome } from "../core/place";
import { message } from "../lib/message";
import { nameOf } from "../lib/names";
import { useStored } from "../lib/stored";

type EarlierCore = Pick<
  Core,
  | "earlierMode"
  | "endEarlierMode"
  | "turnIsolationOffAll"
  | "daemonStatus"
  | "listBots"
  | "participants"
>;

type Answer = Awaited<ReturnType<Core["turnIsolationOffAll"]>>;

const READS = 10;
const READ_GAP = 3000;

// Whether developer mode is gone from this PC and its setting is still
// there (ADR-0451 decision 27). A daemon of the earlier release, which
// says the mode is on and names no bot, still has it, so nothing is said
// of it. A daemon not yet up is read again.
function useEarlierMode(core: EarlierCore): [boolean, () => void] {
  const [earlier, setEarlier] = useState(false);
  const [asked, setAsked] = useState(0);
  // A computer that runs no bot is not asked.
  const botsHere = useBotsHere();
  useEffect(() => {
    if (!botsHere) return;
    let live = true;
    let timer: ReturnType<typeof setTimeout>;
    const read = async (left: number) => {
      if (!(await core.earlierMode())) {
        if (live) setEarlier(false);
        return;
      }
      const listing = await core.daemonStatus();
      if (!live) return;
      if (listing.state === ListingState.ListingRead) {
        const { developerMode, unisolated } = listing.status;
        setEarlier(!developerMode || !!unisolated?.length);
      } else if (left > 1) {
        timer = setTimeout(() => void read(left - 1).catch(fail), READ_GAP);
      }
    };
    const fail = (error: unknown) =>
      console.error("the old developer mode was not looked for", error);
    void read(READS).catch(fail);
    return () => {
      live = false;
      clearTimeout(timer);
    };
  }, [core, asked, botsHere]);
  const again = useCallback(() => setAsked((n) => n + 1), []);
  return [earlier, again];
}

// The notice as the app first shows it, once.
export function EarlierModeAnnounce({ core }: { core: EarlierCore }) {
  const [earlier] = useEarlierMode(core);
  const [told, setTold] = useStored(
    "developer-mode-gone-told",
    (stored) => stored === true,
  );
  if (!earlier || told) return null;
  return <EarlierModeDialog core={core} close={() => setTold(() => true)} />;
}

// The notice as Settings keeps it until the old setting is gone.
export function EarlierModeRow({ core }: { core: EarlierCore }) {
  const t = useT();
  const [earlier, again] = useEarlierMode(core);
  const [open, setOpen] = useState(false);
  if (!earlier) return null;
  return (
    <>
      <SettingsRow
        id="developer"
        title={t("earlier.title")}
        detail={<p>{t("earlier.kept")}</p>}
        wrap
      >
        <Button variant="outline" onClick={() => setOpen(true)}>
          {t("earlier.choose")}
        </Button>
      </SettingsRow>
      {open && (
        <EarlierModeDialog
          core={core}
          close={() => {
            setOpen(false);
            again();
          }}
        />
      )}
    </>
  );
}

// Which of the PC's bots run without isolation, none of them chosen, or
// that all stay isolated. close is told however it ends.
function EarlierModeDialog({
  core,
  close,
}: {
  core: EarlierCore;
  close: () => void;
}) {
  const t = useT();
  const [bots, setBots] = useState<{ id: string; called: string }[]>([]);
  const [chosen, setChosen] = useState<string[]>([]);
  const [working, setWorking] = useState(false);
  const [said, setSaid] = useState<string>();
  // The bot with work in hand, which the owner may have stopped.
  const [busy, setBusy] = useState<string>();

  useEffect(() => {
    let live = true;
    Promise.all([core.listBots(), core.participants()]).then(
      ([listing, people]) => {
        const names = nameOf(people);
        if (live) {
          setBots(
            (listing.bots ?? []).map(({ name }) => ({
              id: name,
              called: names(name),
            })),
          );
        }
      },
      (error: unknown) => live && setSaid(message(error, t)),
    );
    return () => {
      live = false;
    };
  }, [core, t]);

  const whyNot = ({ outcome, bot, detail }: Answer): string | undefined => {
    const name = {
      name: bots.find((one) => one.id === bot)?.called ?? bot ?? "",
    };
    switch (outcome) {
      case SwitchOutcome.Switched:
        return undefined;
      case SwitchOutcome.SwitchRefused:
        return t("earlier.refused");
      case SwitchOutcome.SwitchNoPkexec:
        return t("earlier.noPkexec");
      case SwitchOutcome.SwitchNeedsSignIn:
        return t("earlier.needsSignIn", name);
      case SwitchOutcome.SwitchNotAllowed:
        return t("earlier.notAllowed", name);
      case SwitchOutcome.SwitchBusy:
        return t("earlier.busy", name);
      default:
        return t("earlier.failed", { reason: detail ?? "" });
    }
  };

  const ask = (answer: Promise<Answer>) => {
    setWorking(true);
    setSaid(undefined);
    setBusy(undefined);
    answer
      .then(
        (one) => {
          const why = whyNot(one);
          if (why === undefined) return close();
          setSaid(why);
          if (one.outcome === SwitchOutcome.SwitchBusy) setBusy(one.bot);
        },
        (error: unknown) => setSaid(message(error, t)),
      )
      .finally(() => setWorking(false));
  };

  return (
    <Dialog open onOpenChange={(open) => !open && !working && close()}>
      <DialogContent
        showCloseButton={false}
        className="flex max-h-[calc(100%-2rem)] flex-col gap-3 overflow-y-auto p-6 sm:max-w-lg"
      >
        <DialogTitle className="text-xl font-bold">
          {t("earlier.title")}
        </DialogTitle>
        <DialogDescription>{t("earlier.ask")}</DialogDescription>
        <ul className="flex flex-col gap-1">
          {bots.map(({ id, called }) => (
            <li key={id}>
              <label className="flex items-center gap-2 text-sm">
                <input
                  type="checkbox"
                  checked={chosen.includes(id)}
                  disabled={working}
                  onChange={(event) => {
                    const on = event.target.checked;
                    setChosen((old) =>
                      on ? [...old, id] : old.filter((one) => one !== id),
                    );
                  }}
                />
                {called}
              </label>
            </li>
          ))}
        </ul>
        <p className="text-xs text-muted-foreground">{t("earlier.password")}</p>
        {said && (
          <div className="flex flex-wrap items-center gap-3">
            <p role="alert" className="text-sm text-danger">
              {said}
            </p>
            {busy && (
              <Button
                variant="outline"
                size="sm"
                disabled={working}
                onClick={() => ask(core.turnIsolationOffAll(chosen, true))}
              >
                {t("unisolate.stopNow")}
              </Button>
            )}
          </div>
        )}
        <div className="flex flex-wrap justify-end gap-2">
          <Button variant="ghost" disabled={working} onClick={close}>
            {t("earlier.later")}
          </Button>
          <Button
            variant="outline"
            disabled={working}
            onClick={() => ask(core.endEarlierMode())}
          >
            {t("earlier.keep")}
          </Button>
          <Button
            disabled={working || chosen.length === 0}
            onClick={() => ask(core.turnIsolationOffAll(chosen, false))}
          >
            {working ? t("earlier.working") : t("earlier.act")}
          </Button>
        </div>
      </DialogContent>
    </Dialog>
  );
}

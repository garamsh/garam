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
import { useBotsHere, usePlatform } from "../lib/platform";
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
  | "previewIsolationOff"
  | "readBot"
  | "automationRows"
>;

type Answer = Awaited<ReturnType<Core["turnIsolationOffAll"]>>;

// A daemon that restarts takes up to two minutes, and the one of the
// earlier release may still answer until then.
const READ_GAP = 3000;
const LATER_GAP = 30_000;
const SOON = 40;

// Whether developer mode is gone from this PC and its setting is still
// there (ADR-0451 decision 27), and whether the setting is known to be
// gone. A daemon of the earlier release, which says the mode is on and
// names no bot, still has it, so nothing is said of it until another
// answers.
function useEarlierMode(core: EarlierCore): {
  earlier: boolean;
  gone: boolean;
  again: () => void;
} {
  const [found, setFound] = useState<"earlier" | "gone">();
  const [asked, setAsked] = useState(0);
  // A computer that runs no bot is not asked, nor is one whose bots are
  // in a separate space, which never had the setting.
  const botsHere = useBotsHere();
  const { botsApart } = usePlatform();
  useEffect(() => {
    if (!botsHere || botsApart) return;
    let live = true;
    let reads = 0;
    let timer: ReturnType<typeof setTimeout>;
    const later = () => {
      if (!live) return;
      reads += 1;
      timer = setTimeout(look, reads < SOON ? READ_GAP : LATER_GAP);
    };
    const read = async () => {
      if (!(await core.earlierMode())) {
        if (live) setFound("gone");
        return;
      }
      const listing = await core.daemonStatus();
      if (!live) return;
      if (listing.state === ListingState.ListingRead) {
        const { developerMode, unisolated } = listing.status;
        if (!developerMode || !!unisolated?.length) {
          setFound("earlier");
          return;
        }
      }
      later();
    };
    const look = () =>
      void read().catch((error: unknown) => {
        console.error("the old developer mode was not looked for", error);
        later();
      });
    look();
    return () => {
      live = false;
      clearTimeout(timer);
    };
  }, [core, asked, botsHere, botsApart]);
  const again = useCallback(() => setAsked((n) => n + 1), []);
  return { earlier: found === "earlier", gone: found === "gone", again };
}

// The notice as the app first shows it, once for each time the setting
// is found.
export function EarlierModeAnnounce({ core }: { core: EarlierCore }) {
  const { earlier, gone } = useEarlierMode(core);
  const [told, setTold] = useStored(
    "developer-mode-gone-told",
    (stored) => stored === true,
  );
  useEffect(() => {
    if (gone && told) setTold(() => false);
  }, [gone, told, setTold]);
  if (!earlier || told) return null;
  return <EarlierModeDialog core={core} close={() => setTold(() => true)} />;
}

// The notice as Settings keeps it until the old setting is gone.
export function EarlierModeRow({ core }: { core: EarlierCore }) {
  const t = useT();
  const { earlier, again } = useEarlierMode(core);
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

// What one chosen bot's isolation being off changes and stops (ADR-0451
// decision 21).
type About = {
  stops: string[];
  apiKey: boolean;
  outcome: SwitchOutcome;
  detail?: string;
  webhooks: number;
  instructions: string;
};

async function about(core: EarlierCore, bot: string): Promise<About> {
  const [preview, settings, rows] = await Promise.all([
    core.previewIsolationOff(bot),
    core.readBot(bot),
    core.automationRows(),
  ]);
  return {
    stops: preview.stops ?? [],
    apiKey: !!preview.apiKey,
    outcome: preview.outcome,
    detail: preview.detail,
    webhooks: rows.filter(
      (row) => row.bot === bot && row.automation?.spec.webhook,
    ).length,
    instructions: settings.settings.definition.soul,
  };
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
  const [bots, setBots] = useState<{ id: string; called: string }[]>();
  // The bots that already run without isolation.
  const [off, setOff] = useState<string[]>([]);
  const [chosen, setChosen] = useState<string[]>([]);
  const [details, setDetails] = useState<Record<string, About>>({});
  const [working, setWorking] = useState(false);
  const [said, setSaid] = useState<string>();
  // Some chosen bot has work in hand, which the owner may have stopped.
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    let live = true;
    Promise.all([
      core.listBots(),
      core.participants(),
      core.daemonStatus(),
    ]).then(
      ([listing, people, daemon]) => {
        const names = nameOf(people);
        if (!live) return;
        setOff(
          daemon.state === ListingState.ListingRead
            ? (daemon.status.unisolated ?? [])
            : [],
        );
        setBots(
          (listing.bots ?? []).map(({ name }) => ({
            id: name,
            called: names(name),
          })),
        );
      },
      (error: unknown) => live && setSaid(message(error, t)),
    );
    return () => {
      live = false;
    };
  }, [core, t]);

  const called = (id: string) =>
    bots?.find((one) => one.id === id)?.called ?? id;

  const read = (ids: string[]) =>
    Promise.all(ids.map(async (id) => [id, await about(core, id)] as const));

  const choose = (id: string, on: boolean) => {
    setChosen((old) => (on ? [...old, id] : old.filter((one) => one !== id)));
    // What was said was of the bots chosen then.
    setSaid(undefined);
    setBusy(false);
    if (!on) return;
    about(core, id).then(
      (one) => setDetails((old) => ({ ...old, [id]: one })),
      (error: unknown) => setSaid(message(error, t)),
    );
  };

  const whyNot = (
    { outcome, bot, detail }: Answer,
    stop: boolean,
  ): string | undefined => {
    const name = { name: called(bot ?? "") };
    switch (outcome) {
      case SwitchOutcome.Switched:
        return undefined;
      case SwitchOutcome.SwitchRefused:
        // The work stopped for the switch stays stopped.
        return stop ? t("unisolate.refusedStopped") : t("earlier.refused");
      case SwitchOutcome.SwitchNoPkexec:
        return t("earlier.noPkexec");
      case SwitchOutcome.SwitchNeedsSignIn:
        return t("earlier.needsSignIn", name);
      case SwitchOutcome.SwitchNotAllowed:
        return t("earlier.notAllowed", name);
      case SwitchOutcome.SwitchMayBeOff:
        return t("earlier.mayBeOff", { reason: detail ?? "" });
      default:
        return t("earlier.failed", { reason: detail ?? "" });
    }
  };

  const run = (work: () => Promise<void>) => {
    setWorking(true);
    setSaid(undefined);
    setBusy(false);
    work()
      .catch((error: unknown) => setSaid(message(error, t)))
      .finally(() => setWorking(false));
  };

  const turnOff = (stop: boolean) =>
    run(async () => {
      // Read again just before: the instructions may have changed.
      const now = Object.fromEntries(await read(chosen));
      setDetails((old) => ({ ...old, ...now }));
      if (
        chosen.some((id) => now[id].instructions !== details[id]?.instructions)
      ) {
        setSaid(t("unisolate.instructionsChanged"));
        return;
      }
      const answer = await core.turnIsolationOffAll(chosen, stop);
      if (answer.outcome === SwitchOutcome.SwitchBusy) {
        const later = await read(chosen);
        const names = later
          .filter(
            ([id, one]) =>
              id === answer.bot || one.outcome === SwitchOutcome.SwitchBusy,
          )
          .map(([id]) => called(id));
        setSaid(t("earlier.busy", { name: names.join(", ") }));
        setBusy(true);
        return;
      }
      const why = whyNot(answer, stop);
      if (why === undefined) return close();
      setSaid(why);
    });

  const keep = () =>
    run(async () => {
      const why = whyNot(await core.endEarlierMode(off), false);
      if (why === undefined) return close();
      setSaid(why);
    });

  const ready = chosen.every((id) => details[id]);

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
        {off.length > 0 && (
          <p className="text-sm">
            {t("earlier.alreadyOff", { names: off.map(called).join(", ") })}
          </p>
        )}
        <ul className="flex flex-col gap-1">
          {(bots ?? [])
            .filter(({ id }) => !off.includes(id))
            .map(({ id, called }) => (
              <li key={id} className="flex flex-col gap-1">
                <label className="flex items-center gap-2 text-sm">
                  <input
                    type="checkbox"
                    checked={chosen.includes(id)}
                    disabled={working}
                    onChange={(event) => choose(id, event.target.checked)}
                  />
                  {called}
                </label>
                {chosen.includes(id) && details[id] && (
                  <BotChange name={called} about={details[id]} />
                )}
              </li>
            ))}
        </ul>
        {chosen.length > 0 && (
          <>
            <p className="text-sm">{t("earlier.reaches")}</p>
            <p className="text-sm">{t("unisolate.passwordNote")}</p>
          </>
        )}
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
                onClick={() => turnOff(true)}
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
          <Button variant="outline" disabled={working || !bots} onClick={keep}>
            {t("earlier.keep")}
          </Button>
          <Button
            disabled={working || chosen.length === 0 || !ready}
            onClick={() => turnOff(false)}
          >
            {working ? t("earlier.working") : t("earlier.act")}
          </Button>
        </div>
      </DialogContent>
    </Dialog>
  );
}

function BotChange({ name, about }: { name: string; about: About }) {
  const t = useT();
  return (
    <div className="ml-6 flex flex-col gap-1 border-l pl-3 text-sm">
      {about.outcome === SwitchOutcome.SwitchFailed && (
        <p className="text-danger">
          {t("unisolate.previewFailed", { reason: about.detail ?? "" })}
        </p>
      )}
      {about.outcome === SwitchOutcome.SwitchNeedsSignIn && (
        <p className="text-danger">{t("earlier.needsSignIn", { name })}</p>
      )}
      {about.outcome === SwitchOutcome.SwitchNotAllowed && (
        <p className="text-danger">{t("earlier.notAllowed", { name })}</p>
      )}
      {about.apiKey && <p>{t("unisolate.usesKey")}</p>}
      {about.stops.length > 0 && (
        <p>{t("unisolate.seats", { names: about.stops.join(", ") })}</p>
      )}
      {about.webhooks > 0 && (
        <p>{t("unisolate.webhooks", { count: String(about.webhooks) })}</p>
      )}
      <p className="text-xs text-muted-foreground">
        {t("unisolate.instructions")}
      </p>
      <p className="max-h-32 overflow-y-auto rounded-lg border p-2 whitespace-pre-wrap">
        {about.instructions}
      </p>
    </div>
  );
}

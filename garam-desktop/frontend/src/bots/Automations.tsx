import { useHeld } from "@garam/design/hooks/use-held";
import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogTitle,
} from "@garam/design/ui/alert-dialog";
import { Button } from "@garam/design/ui/button";
import {
  ArrowUpRightIcon,
  CirclePauseIcon,
  CirclePlayIcon,
  MessageCircleIcon,
  PencilIcon,
  Trash2Icon,
  XIcon,
} from "lucide-react";
import { useContext, useEffect, useState } from "react";

import type {
  Automation,
  AutomationDraft,
  AutomationRow,
  HubCore,
} from "../core/hub";
import { useT } from "../i18n";
import { subjectParticle } from "../lib/josa";
import { message } from "../lib/message";
import { nameOf } from "../lib/names";
import { StopSwitchOpener } from "../lib/stopSwitchOpener";
import { usePolled } from "../lib/usePolled";
import { useReturnable } from "../menu/places";
import { AutomationList, type RowAct } from "./AutomationList";
import { AutomationWebhook } from "./AutomationWebhook";
import { Editor } from "./AutomationEditor";
import { keyOf } from "./automationRows";
import { useStopAll } from "./StopAll";
import { WaitView } from "./WaitView";

interface Ask {
  title: string;
  warn: string;
  confirm: string;
  failed: (reason: string) => string;
  act: () => Promise<unknown>;
}

// What starts the owner's bots by themselves (ADR-0474): the list, and
// the page of one of its rows. With a bot, only that bot's, as its own
// screen shows them; without one, the screen of Settings, with the
// switch that stops all of it.
export function Automations({
  core,
  bot,
  openChat,
  newBot,
  counted,
}: {
  core: HubCore;
  bot?: string;
  openChat?: (bot: string) => void;
  newBot?: () => void;
  // Says how many rows the list holds, for the tab that names them.
  counted?: (count: number) => void;
}) {
  const t = useT();
  const participants = usePolled(core.participants).data;
  const names = nameOf(participants);
  const bots = participants?.filter(
    (one) => one.kind === "bot" && (bot === undefined || one.id === bot),
  );
  const { data: every, failure, refresh } = usePolled(core.automationRows);
  const rows = every?.filter((row) => bot === undefined || row.bot === bot);
  useEffect(() => {
    if (rows) counted?.(rows.length);
  }, [rows?.length]);
  const stop = useStopAll(core);
  const openStopSwitch = useContext(StopSwitchOpener);
  // The row whose page is open, by its key, or "new". What it says is
  // read from the list each time, so the form never saves over a change
  // made while it was away.
  const [open = "", setOpen] = useHeld<string | undefined>(
    { org: "", screen: "automations", id: bot },
    undefined,
  );
  // Back leads from a page to what was on the screen before it.
  useReturnable("automations.open", open, (to) => setOpen(to || undefined));
  // The one just made, until the list holds it.
  const [made, setMade] = useState<Automation>();
  // A webhook as this screen was last told of it. The secret is held
  // here alone, so it is gone once the screen is left.
  const [webhook, setWebhook] = useState<{
    id: string;
    address: string;
    secret: string;
    failure?: string;
  }>();
  const [asked, setAsked] = useState<Ask>();
  const [turnFailure, setTurnFailure] = useState<string>();

  const row: AutomationRow | undefined =
    rows?.find((one) => keyOf(one) === open) ??
    (made && made.id === open
      ? {
          kind: "request",
          bot: made.spec.bot,
          state: "on",
          automation: made,
        }
      : undefined);
  const nameFor = (one: AutomationRow) =>
    one.bot ? names(one.bot) : (one.automation?.id ?? "");

  const close = () => {
    setOpen(undefined);
    setWebhook(undefined);
  };
  const show = (to: string) => {
    setWebhook(undefined);
    setTurnFailure(undefined);
    setOpen(to);
  };

  const hook = (id: string) =>
    core.hookAutomation(id).then(
      (hooked) => {
        setWebhook({ id, ...hooked });
        refresh();
      },
      (error) =>
        setWebhook({
          id,
          address: "",
          secret: "",
          failure: t("automations.addressFailed", {
            reason: message(error, t),
          }),
        }),
    );

  const saved = (one?: Automation, draft?: AutomationDraft) => {
    refresh();
    // One a request starts now stays open for its address and secret.
    if (one && draft?.spec.webhook && !row?.automation?.spec.webhook) {
      setMade(one);
      setOpen(one.id);
      hook(one.id);
    } else close();
  };

  // An automation's row may say it failed while it is off, so only its
  // own switch says which way to turn it.
  const on = (one: AutomationRow) =>
    one.automation
      ? one.automation.spec.on
      : one.state !== "off" && one.state !== "done";
  const turn = (one: AutomationRow) => {
    setTurnFailure(undefined);
    const { automation } = one;
    const off = on(one);
    const failed = (error: unknown) =>
      setTurnFailure(
        t(off ? "automations.turnOffFailed" : "automations.turnOnFailed", {
          reason: message(error, t),
        }),
      );
    const sent = automation
      ? core.changeAutomation(automation.id, {
          instruction: automation.instruction,
          spec: { ...automation.spec, on: !off },
        })
      : core.setBotWaking(one.bot, !off);
    sent.then(refresh, failed);
  };

  const askRemove = (picked: AutomationRow[]) => {
    const [first] = picked;
    const many = picked.length > 1;
    setAsked({
      title: many
        ? t("automations.removeManyAsk", { count: picked.length })
        : t("automations.removeAsk"),
      warn: many
        ? t("automations.removeManyWarn")
        : t("automations.removeWarn", { name: nameFor(first) }),
      confirm: t("automations.remove"),
      failed: (reason) => t("automations.removeFailed", { reason }),
      act: async () => {
        // One at a time: what is gone stays gone if one fails.
        for (const one of picked)
          await core.removeAutomation(one.automation!.id);
        if (picked.some((one) => keyOf(one) === open)) close();
      },
    });
  };
  const askCancel = (one: AutomationRow) =>
    setAsked({
      title: t("automations.cancelWaitAsk"),
      warn: t("automations.cancelWaitWarn", {
        name: nameFor(one),
        ga: subjectParticle(nameFor(one)),
      }),
      confirm: t("automations.cancelWait"),
      failed: (reason) => t("automations.cancelWaitFailed", { reason }),
      act: async () => {
        await core.cancelBotWait(one.bot, one.wait!.id);
        if (keyOf(one) === open) close();
      },
    });

  const toggle = (one: AutomationRow): RowAct => {
    const off = !on(one);
    return {
      label: t(off ? "automations.turnOn" : "automations.turnOff"),
      icon: off ? CirclePlayIcon : CirclePauseIcon,
      act: () => turn(one),
    };
  };
  const acts = (one: AutomationRow): RowAct[] => {
    const edit: RowAct = {
      label: t("automations.edit"),
      icon: PencilIcon,
      act: () => show(keyOf(one)),
    };
    if (one.wait)
      return [
        { ...edit, label: t("automations.open"), icon: ArrowUpRightIcon },
        ...(openChat
          ? [
              {
                label: t("automations.openChat"),
                icon: MessageCircleIcon,
                act: () => openChat(one.bot),
              },
            ]
          : []),
        {
          label: t("automations.cancelWait"),
          icon: XIcon,
          destructive: true,
          act: () => askCancel(one),
        },
      ];
    if (!one.automation)
      // No switch turns on what cannot wake.
      return one.state === "held" ? [edit] : [edit, toggle(one)];
    const remove: RowAct = {
      label: t("automations.remove"),
      icon: Trash2Icon,
      destructive: true,
      act: () => askRemove([one]),
    };
    // A file that holds no automation is changed in the file.
    return one.bot === "" ? [remove] : [edit, toggle(one), remove];
  };

  const dialog = asked && (
    <Confirm ask={asked} close={() => setAsked(undefined)} done={refresh} />
  );

  if (open && bots && (open === "new" || row)) {
    if (row?.wait)
      return (
        <>
          <WaitView
            row={row}
            name={nameFor(row)}
            back={close}
            openChat={openChat && (() => openChat(row.bot))}
            cancel={() => askCancel(row)}
          />
          {dialog}
        </>
      );
    const automation = open === "new" ? undefined : row?.automation;
    const told = automation && webhook?.id === automation.id ? webhook : null;
    return (
      <>
        <Editor
          key={open}
          core={core}
          bots={bots}
          row={open === "new" ? undefined : row}
          bot={bot}
          back={close}
          saved={saved}
          remove={() => row && askRemove([row])}
          webhook={
            automation?.spec.webhook ? (
              <AutomationWebhook
                key={automation.id}
                address={told?.address || automation.status.address || ""}
                secret={told?.secret ?? ""}
                failure={told?.failure}
                make={() => hook(automation.id)}
                replace={(address) =>
                  core
                    .replaceAutomationSecret(automation.id)
                    .then((secret) =>
                      setWebhook({ id: automation.id, address, secret }),
                    )
                }
              />
            ) : undefined
          }
        />
        {dialog}
      </>
    );
  }

  const create = (
    <Button
      type="button"
      size="lg"
      className="px-4"
      onClick={() => show("new")}
      disabled={!bots}
    >
      {t("automations.new")}
    </Button>
  );
  const noBot = bot === undefined && bots?.length === 0;

  return (
    <section
      aria-label={t("automations.title")}
      data-wide
      className="flex flex-col gap-4"
    >
      {bot === undefined && (
        <header className="flex min-h-11 flex-wrap items-center gap-6">
          <h1 className="screen-title mr-auto">{t("automations.title")}</h1>
          {stop.control}
          {!noBot && create}
        </header>
      )}
      {bot === undefined
        ? stop.notices
        : stop.on && (
            <p className="flex items-center gap-3 rounded-lg bg-muted px-4 py-3 text-sm">
              <CirclePauseIcon
                aria-hidden
                className="size-4 shrink-0 text-muted-foreground"
              />
              {t("stopSwitch.held")}
              {openStopSwitch && (
                <button
                  type="button"
                  onClick={openStopSwitch}
                  className="cursor-pointer underline underline-offset-3"
                >
                  {t("stopSwitch.turnOff")}
                </button>
              )}
            </p>
          )}
      {failure && (
        <p role="alert" className="text-sm text-danger">
          {t("automations.unreadable", { reason: failure })}
        </p>
      )}
      {turnFailure && (
        <p role="alert" className="text-sm text-danger">
          {turnFailure}
        </p>
      )}
      {noBot ? (
        <div className="flex flex-col items-center gap-4 py-[36vh]">
          <p className="text-lg font-semibold">{t("automations.needBot")}</p>
          {newBot && (
            <Button type="button" variant="outline" size="lg" onClick={newBot}>
              {t("automations.newBot")}
            </Button>
          )}
        </div>
      ) : rows?.length === 0 ? (
        <div className="flex flex-col items-start gap-3">
          <p className="text-sm text-muted-foreground">
            {t("automations.none")}
          </p>
          {bot !== undefined && create}
        </div>
      ) : (
        rows && (
          <AutomationList
            rows={rows}
            names={names}
            hideBot={bot !== undefined}
            action={bot === undefined ? undefined : create}
            open={(one) => show(keyOf(one))}
            acts={acts}
            removeMany={askRemove}
          />
        )
      )}
      {dialog}
    </section>
  );
}

function Confirm({
  ask,
  close,
  done,
}: {
  ask: Ask;
  close: () => void;
  done: () => void;
}) {
  const t = useT();
  const [working, setWorking] = useState(false);
  const [failure, setFailure] = useState<string>();
  const confirm = () => {
    setWorking(true);
    setFailure(undefined);
    ask.act().then(
      () => {
        done();
        close();
      },
      (error: unknown) => {
        done();
        setFailure(ask.failed(message(error, t)));
        setWorking(false);
      },
    );
  };
  return (
    <AlertDialog open onOpenChange={(open) => !open && !working && close()}>
      <AlertDialogContent className="gap-3 p-6 data-[size=default]:max-w-lg data-[size=default]:sm:max-w-lg">
        <AlertDialogTitle className="text-xl font-bold">
          {ask.title}
        </AlertDialogTitle>
        <AlertDialogDescription>{ask.warn}</AlertDialogDescription>
        {failure && (
          <p role="alert" className="text-xs text-danger">
            {failure}
          </p>
        )}
        <div className="flex justify-end gap-2">
          <AlertDialogCancel disabled={working}>
            {t("automations.cancel")}
          </AlertDialogCancel>
          <Button variant="destructive" onClick={confirm} disabled={working}>
            {ask.confirm}
          </Button>
        </div>
      </AlertDialogContent>
    </AlertDialog>
  );
}

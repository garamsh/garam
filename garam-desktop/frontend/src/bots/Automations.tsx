import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogTitle,
} from "@garam/design/ui/alert-dialog";
import { Badge } from "@garam/design/ui/badge";
import { Button } from "@garam/design/ui/button";
import { useHeld } from "@garam/design/hooks/use-held";
import {
  SettingsButton,
  SettingsFailure,
  SettingsList,
  SettingsRow,
  SettingsSection,
  SettingsEmpty,
} from "@garam/design/settings/frame";
import { useContext, useState } from "react";

import { AutomationForm } from "./AutomationForm";
import { AutomationWebhook } from "./AutomationWebhook";
import type { Automation, AutomationDraft, HubCore } from "../core/hub";
import { useFormat, useT } from "../i18n";
import { message } from "../lib/message";
import { StopSwitchOpener } from "../lib/stopSwitchOpener";
import { nameOf, type Names } from "../lib/names";
import { moment, scheduleWords } from "./schedule";
import { usePolled } from "../lib/usePolled";

const draftOf = ({ spec, instruction }: Automation): AutomationDraft => ({
  spec,
  instruction,
});

// The owner's automations: each one's bot, schedule and instruction,
// when it last fired and fires next and why its last firing failed, and
// the forms that create and change one. With a bot, only that bot's, which are the
// ones its screen shows.
export function Automations({ core, bot }: { core: HubCore; bot?: string }) {
  const t = useT();
  const participants = usePolled(core.participants).data;
  const names = nameOf(participants);
  const bots = participants?.filter(
    (one) => one.kind === "bot" && (bot === undefined || one.id === bot),
  );
  const { data: every, failure, refresh } = usePolled(core.automations);
  const stopped = !!usePolled(core.stopSwitch).data?.on;
  const openStopSwitch = useContext(StopSwitchOpener);
  const all =
    bot === undefined ? every : every?.filter((one) => one.spec.bot === bot);
  // The one being changed, by its id, or "new" for the form of a new
  // one. What it says is read from the list each time, so the form
  // never saves over a change made while it was away.
  const [held, setEditing] = useHeld<string | undefined>(
    { org: "", screen: "automations", id: bot },
    undefined,
  );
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
  // One no longer listed, or not read yet, is not being changed.
  const editing =
    held === "new"
      ? held
      : (every?.find((one) => one.id === held) ??
        (made && made.id === held ? made : undefined));
  const [removing, setRemoving] = useState<Automation>();
  const [turnFailure, setTurnFailure] = useState<string>();

  if (editing && bots) {
    const hook = (id: string) =>
      core.hookAutomation(id).then(
        (made) => {
          setWebhook({ id, ...made });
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
    const replace = (id: string, address: string) =>
      core
        .replaceAutomationSecret(id)
        .then((secret) => setWebhook({ id, address, secret }));
    const close = () => {
      setEditing(undefined);
      setWebhook(undefined);
    };
    const saved = () => {
      // Another one opened since this save was sent stays open.
      setEditing((was) => (was === held ? undefined : was));
      setWebhook(undefined);
      refresh();
    };
    return (
      <AutomationForm
        about={{
          org: "",
          screen: "automationForm",
          id: `${bot ?? ""}/${editing === "new" ? "" : editing.id}`,
        }}
        bots={bots}
        editing={editing === "new" ? undefined : editing}
        save={(draft) =>
          (editing === "new"
            ? core.createAutomation(draft)
            : core.changeAutomation(editing.id, draft)
          ).then((one) => {
            // One a request starts now stays open for its address and
            // secret.
            if (!draft.spec.webhook) return saved();
            if (editing !== "new" && editing.spec.webhook) return saved();
            setMade(one);
            setEditing((was) => (was === held ? one.id : was));
            return hook(one.id);
          })
        }
        cancel={close}
        unusable={core.automationUnusable}
        webhook={
          editing !== "new" && editing.spec.webhook ? (
            <AutomationWebhook
              key={editing.id}
              address={
                (webhook?.id === editing.id && webhook.address) ||
                editing.status.address ||
                ""
              }
              secret={webhook?.id === editing.id ? webhook.secret : ""}
              failure={webhook?.id === editing.id ? webhook.failure : ""}
              make={() => hook(editing.id)}
              replace={(address) => replace(editing.id, address)}
            />
          ) : undefined
        }
      />
    );
  }

  const turn = (one: Automation) => {
    setTurnFailure(undefined);
    core
      .changeAutomation(one.id, {
        ...draftOf(one),
        spec: { ...one.spec, on: !one.spec.on },
      })
      .then(refresh, (error) =>
        setTurnFailure(
          t(
            one.spec.on
              ? "automations.turnOffFailed"
              : "automations.turnOnFailed",
            {
              reason: message(error),
            },
          ),
        ),
      );
  };

  return (
    <SettingsSection
      id={bot === undefined ? "automations" : undefined}
      title={bot === undefined ? t("automations.title") : undefined}
      action={
        // With no bot, the line below says what comes first.
        bots?.length !== 0 && (
          <SettingsButton onClick={() => setEditing("new")} disabled={!bots}>
            {t("automations.new")}
          </SettingsButton>
        )
      }
    >
      {bot === undefined && bots?.length === 0 && (
        <SettingsEmpty>{t("automations.needBot")}</SettingsEmpty>
      )}
      {/* Settings shows the switch right above its list. */}
      {stopped && bot !== undefined && (
        <p className="text-xs">
          {t("stopSwitch.held")}{" "}
          {openStopSwitch && (
            <button
              type="button"
              onClick={openStopSwitch}
              className="font-semibold whitespace-nowrap underline underline-offset-3"
            >
              {t("stopSwitch.turnOff")}
            </button>
          )}
        </p>
      )}
      {failure && (
        <SettingsFailure>
          {t("automations.unreadable", { reason: failure })}
        </SettingsFailure>
      )}
      {turnFailure && <SettingsFailure>{turnFailure}</SettingsFailure>}
      {all?.length === 0 && bots?.length !== 0 && (
        <SettingsEmpty>{t("automations.none")}</SettingsEmpty>
      )}
      {all && all.length > 0 && (
        <SettingsList label={t("automations.title")}>
          {all.map((one) => (
            <li key={one.id} aria-label={names(one.spec.bot)}>
              <Row
                one={one}
                names={names}
                stopped={stopped}
                edit={() => setEditing(one.id)}
                turn={() => turn(one)}
                remove={() => setRemoving(one)}
              />
            </li>
          ))}
        </SettingsList>
      )}
      {removing && (
        <RemoveDialog
          one={removing}
          names={names}
          remove={() => core.removeAutomation(removing.id).then(refresh)}
          close={() => setRemoving(undefined)}
        />
      )}
    </SettingsSection>
  );
}

function Row({
  one,
  names,
  stopped,
  edit,
  turn,
  remove,
}: {
  one: Automation;
  names: Names;
  // The stop switch is on, so nothing fires.
  stopped: boolean;
  edit: () => void;
  turn: () => void;
  remove: () => void;
}) {
  const t = useT();
  const format = useFormat();
  return (
    <SettingsRow
      title={
        <>
          <span className="truncate">{names(one.spec.bot)}</span>
          {!one.spec.on && (
            <Badge variant="secondary">{t("automations.off")}</Badge>
          )}
          {(one.spec.webhook || one.spec.schedule) && (
            <span className="ml-auto font-normal">
              {one.spec.schedule
                ? scheduleWords(t, one.spec.schedule)
                : t("automations.webhook")}
            </span>
          )}
        </>
      }
      detail={
        <div className="flex flex-col gap-1">
          <p className="line-clamp-3 whitespace-pre-wrap">{one.instruction}</p>
          {one.status.held && (
            <p>
              {t(
                one.status.unchecked
                  ? "automations.unchecked"
                  : one.status.restart
                    ? "automations.restart"
                    : one.status.checkKey
                      ? "automations.checkKey"
                      : "automations.held",
              )}
            </p>
          )}
          {one.status.error && (
            <p role="alert" className="text-danger">
              {/* The core's word for a bot on a model its key refuses. */}
              {one.status.error === "model"
                ? t("automations.noModel")
                : t("automations.failed", { reason: one.status.error })}
            </p>
          )}
          <dl className="grid grid-cols-[auto_1fr] gap-x-3">
            <dt>{t("automations.lastFired")}</dt>
            <dd className="text-foreground">
              {one.status.lastFiredAt
                ? moment(format, one.status.lastFiredAt)
                : t("automations.never")}
            </dd>
            {!one.status.held && !one.spec.webhook && (
              <>
                <dt>{t("automations.next")}</dt>
                <dd className="text-foreground">
                  {stopped && one.spec.on
                    ? t("automations.noneWhileStopped")
                    : one.status.nextAt
                      ? moment(format, one.status.nextAt)
                      : t("automations.noneWhileOff")}
                </dd>
              </>
            )}
          </dl>
        </div>
      }
      wrap
    >
      <div className="flex w-full justify-end gap-2">
        {/* A file that holds no automation is changed in the file. */}
        {one.spec.bot !== "" && (
          <>
            <SettingsButton onClick={edit}>
              {t("automations.change")}
            </SettingsButton>
            <SettingsButton onClick={turn}>
              {one.spec.on ? t("automations.turnOff") : t("automations.turnOn")}
            </SettingsButton>
          </>
        )}
        <SettingsButton variant="ghost" onClick={remove}>
          {t("automations.remove")}
        </SettingsButton>
      </div>
    </SettingsRow>
  );
}

function RemoveDialog({
  one,
  names,
  remove,
  close,
}: {
  one: Automation;
  names: Names;
  remove: () => Promise<void>;
  close: () => void;
}) {
  const t = useT();
  const [working, setWorking] = useState(false);
  const [failure, setFailure] = useState<string>();
  const confirm = () => {
    setWorking(true);
    setFailure(undefined);
    remove().then(close, (error) => {
      setFailure(t("automations.removeFailed", { reason: message(error) }));
      setWorking(false);
    });
  };
  return (
    <AlertDialog open onOpenChange={(open) => !open && !working && close()}>
      <AlertDialogContent className="gap-3 p-6 data-[size=default]:max-w-lg data-[size=default]:sm:max-w-lg">
        <AlertDialogTitle className="text-xl font-bold">
          {t("automations.removeAsk")}
        </AlertDialogTitle>
        <AlertDialogDescription>
          {t("automations.removeWarn", { name: names(one.spec.bot) })}
        </AlertDialogDescription>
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
            {t("automations.remove")}
          </Button>
        </div>
      </AlertDialogContent>
    </AlertDialog>
  );
}

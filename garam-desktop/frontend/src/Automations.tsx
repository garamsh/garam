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
import { useState } from "react";

import { AutomationForm } from "./AutomationForm";
import { Disclosure } from "./Disclosure";
import type { Automation, AutomationDraft, HubCore } from "./hub";
import { useFormat, useT } from "./i18n";
import { message } from "./message";
import { nameOf, type Names } from "./names";
import { moment, scheduleWords } from "./schedule";
import { usePolled } from "./usePolled";

const draftOf = ({ spec, instruction }: Automation): AutomationDraft => ({
  spec,
  instruction,
});

// The owner's automations: each one's bot, schedule and instruction,
// when it last fired and fires next and why its last firing failed, and
// the forms that create and change one. Each is a markdown file in the
// folder the list names. With a bot, only that bot's, which are the
// ones its screen shows.
export function Automations({ core, bot }: { core: HubCore; bot?: string }) {
  const t = useT();
  const participants = usePolled(core.participants).data;
  const names = nameOf(participants);
  const bots = participants?.filter(
    (one) => one.kind === "bot" && (bot === undefined || one.id === bot),
  );
  const { data: every, failure, refresh } = usePolled(core.automations);
  const folder = usePolled(core.automationFolder).data;
  const all =
    bot === undefined ? every : every?.filter((one) => one.spec.bot === bot);
  // The one being changed, by its id, or "new" for the form of a new
  // one. What it says is read from the list each time, so the form
  // never saves over a change made while it was away.
  const [held, setEditing] = useHeld<string | undefined>(
    { org: "", screen: "automations", id: bot },
    undefined,
  );
  // One no longer listed, or not read yet, is not being changed.
  const editing = held === "new" ? held : every?.find((one) => one.id === held);
  const [removing, setRemoving] = useState<Automation>();
  const [turnFailure, setTurnFailure] = useState<string>();

  if (editing && bots) {
    const saved = () => {
      // Another one opened since this save was sent stays open.
      setEditing((was) => (was === held ? undefined : was));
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
          ).then(saved)
        }
        cancel={() => setEditing(undefined)}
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
    <div className="flex flex-col gap-4">
      <div
        className={`flex items-center gap-4 ${bot === undefined ? "justify-between pt-2" : "justify-end"}`}
      >
        {bot === undefined && (
          <h2 className="text-lg font-semibold">{t("automations.title")}</h2>
        )}
        {/* With no bot, the line below says what comes first. */}
        {bots?.length !== 0 && (
          <Button onClick={() => setEditing("new")} disabled={!bots}>
            {t("automations.new")}
          </Button>
        )}
      </div>
      {bot === undefined && folder && (
        // Where the files are is there for the one who looks for it,
        // not a path spelled out in the list's first line.
        <Disclosure label={t("automations.where")}>
          {t("automations.folder", { folder })}
        </Disclosure>
      )}
      {bot === undefined && bots?.length === 0 && (
        <p className="text-sm text-muted-foreground">
          {t("automations.needBot")}
        </p>
      )}
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {t("automations.unreadable", { reason: failure })}
        </p>
      )}
      {turnFailure && (
        <p role="alert" className="text-xs text-danger">
          {turnFailure}
        </p>
      )}
      {all?.length === 0 && bots?.length !== 0 && (
        <p className="text-sm text-muted-foreground">{t("automations.none")}</p>
      )}
      {all && all.length > 0 && (
        <ul
          aria-label={t("automations.title")}
          className="divide-y rounded-xl border bg-card"
        >
          {all.map((one) => (
            <li key={one.id} aria-label={names(one.spec.bot)}>
              <Row
                one={one}
                names={names}
                edit={() => setEditing(one.id)}
                turn={() => turn(one)}
                remove={() => setRemoving(one)}
              />
            </li>
          ))}
        </ul>
      )}
      {removing && (
        <RemoveDialog
          one={removing}
          names={names}
          remove={() => core.removeAutomation(removing.id).then(refresh)}
          close={() => setRemoving(undefined)}
        />
      )}
    </div>
  );
}

function Row({
  one,
  names,
  edit,
  turn,
  remove,
}: {
  one: Automation;
  names: Names;
  edit: () => void;
  turn: () => void;
  remove: () => void;
}) {
  const t = useT();
  const format = useFormat();
  return (
    <div className="flex flex-col gap-2 px-4 py-3">
      <div className="flex items-center gap-2">
        <span className="truncate text-sm font-semibold">
          {names(one.spec.bot)}
        </span>
        {!one.spec.on && (
          <Badge variant="secondary">{t("automations.off")}</Badge>
        )}
        {one.spec.schedule && (
          <span className="ml-auto text-sm">
            {scheduleWords(t, one.spec.schedule)}
          </span>
        )}
      </div>
      <p className="line-clamp-3 text-sm whitespace-pre-wrap text-muted-foreground">
        {one.instruction}
      </p>
      {one.status.held && (
        <p className="text-xs text-muted-foreground">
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
        <p role="alert" className="text-xs text-danger">
          {t("automations.failed", { reason: one.status.error })}
        </p>
      )}
      <dl className="grid grid-cols-[auto_1fr] gap-x-3 text-xs">
        <dt className="text-muted-foreground">{t("automations.lastFired")}</dt>
        <dd>
          {one.status.lastFiredAt
            ? moment(format, one.status.lastFiredAt)
            : t("automations.never")}
        </dd>
        {!one.status.held && (
          <>
            <dt className="text-muted-foreground">{t("automations.next")}</dt>
            <dd>
              {one.status.nextAt
                ? moment(format, one.status.nextAt)
                : t("automations.noneWhileOff")}
            </dd>
          </>
        )}
      </dl>
      <div className="flex justify-end gap-2">
        {/* A file that holds no automation is changed in the file. */}
        {one.spec.bot !== "" && (
          <>
            <Button size="sm" variant="outline" onClick={edit}>
              {t("automations.change")}
            </Button>
            <Button size="sm" variant="outline" onClick={turn}>
              {one.spec.on ? t("automations.turnOff") : t("automations.turnOn")}
            </Button>
          </>
        )}
        <Button size="sm" variant="ghost" onClick={remove}>
          {t("automations.remove")}
        </Button>
      </div>
    </div>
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

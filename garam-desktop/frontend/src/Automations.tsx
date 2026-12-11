import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogTitle,
} from "@garam/design/ui/alert-dialog";
import { Badge } from "@garam/design/ui/badge";
import { Button } from "@garam/design/ui/button";
import { useState } from "react";

import { AutomationForm } from "./AutomationForm";
import type { Automation, AutomationDraft, HubCore } from "./hub";
import { message } from "./message";
import { nameOf, type Names } from "./names";
import { moment, scheduleWords } from "./schedule";
import { usePolled } from "./usePolled";

const draftOf = ({ bot, schedule, text, on }: Automation): AutomationDraft => ({
  bot,
  schedule,
  text,
  on,
});

// The owner's automations: each one's bot, schedule and text, when it
// last fired and fires next, and the forms that create and change one.
// With a bot, only that bot's, which are the ones its screen shows.
export function Automations({ core, bot }: { core: HubCore; bot?: string }) {
  const participants = usePolled(core.participants).data;
  const names = nameOf(participants);
  const bots = participants?.filter(
    (one) => one.kind === "bot" && (bot === undefined || one.id === bot),
  );
  const { data: every, failure, refresh } = usePolled(core.automations);
  const all =
    bot === undefined ? every : every?.filter((one) => one.bot === bot);
  // "new" for the form of a new one.
  const [editing, setEditing] = useState<Automation | "new">();
  const [removing, setRemoving] = useState<Automation>();
  const [turnFailure, setTurnFailure] = useState<string>();

  if (editing && bots) {
    const saved = () => {
      setEditing(undefined);
      refresh();
    };
    return (
      <AutomationForm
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
      .changeAutomation(one.id, { ...draftOf(one), on: !one.on })
      .then(refresh, (error) =>
        setTurnFailure(
          `Couldn’t turn the automation ${one.on ? "off" : "on"}: ${message(error)}`,
        ),
      );
  };

  return (
    <div className="flex flex-col gap-4">
      <div
        className={`flex items-center gap-4 ${bot === undefined ? "justify-between pt-2" : "justify-end"}`}
      >
        {bot === undefined && (
          <h1 className="text-2xl font-bold tracking-tight">Automations</h1>
        )}
        <Button onClick={() => setEditing("new")} disabled={!bots?.length}>
          New automation
        </Button>
      </div>
      {bot === undefined && bots?.length === 0 && (
        <p className="text-sm text-muted-foreground">
          An automation is for a bot. Create one in Chat first.
        </p>
      )}
      {failure && (
        <p role="alert" className="text-xs text-danger">
          Couldn’t read the automations: {failure}
        </p>
      )}
      {turnFailure && (
        <p role="alert" className="text-xs text-danger">
          {turnFailure}
        </p>
      )}
      {all?.length === 0 && (
        <p className="text-sm text-muted-foreground">No automations yet.</p>
      )}
      {all && all.length > 0 && (
        <ul
          aria-label="Automations"
          className="divide-y rounded-xl border bg-card"
        >
          {all.map((one) => (
            <li key={one.id} aria-label={names(one.bot)}>
              <Row
                one={one}
                names={names}
                edit={() => setEditing(one)}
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
  return (
    <div className="flex flex-col gap-2 px-4 py-3">
      <div className="flex items-center gap-2">
        <span className="truncate text-sm font-semibold">{names(one.bot)}</span>
        {!one.on && <Badge variant="secondary">Off</Badge>}
        <span className="ml-auto text-sm">{scheduleWords(one.schedule)}</span>
      </div>
      <p className="line-clamp-3 text-sm whitespace-pre-wrap text-muted-foreground">
        {one.text}
      </p>
      <dl className="grid grid-cols-[auto_1fr] gap-x-3 text-xs">
        <dt className="text-muted-foreground">Last fired</dt>
        <dd>{one.lastFiredAt ? moment(one.lastFiredAt) : "Never"}</dd>
        <dt className="text-muted-foreground">Next</dt>
        <dd>{one.nextAt ? moment(one.nextAt) : "None while off"}</dd>
      </dl>
      <div className="flex justify-end gap-2">
        <Button size="sm" variant="outline" onClick={edit}>
          Change
        </Button>
        <Button size="sm" variant="outline" onClick={turn}>
          {one.on ? "Turn off" : "Turn on"}
        </Button>
        <Button size="sm" variant="ghost" onClick={remove}>
          Remove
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
  const [working, setWorking] = useState(false);
  const [failure, setFailure] = useState<string>();
  const confirm = () => {
    setWorking(true);
    setFailure(undefined);
    remove().then(close, (error) => {
      setFailure(`Couldn’t remove the automation: ${message(error)}`);
      setWorking(false);
    });
  };
  return (
    <AlertDialog open onOpenChange={(open) => !open && !working && close()}>
      <AlertDialogContent className="gap-3 p-6 data-[size=default]:max-w-lg data-[size=default]:sm:max-w-lg">
        <AlertDialogTitle className="text-xl font-bold">
          Remove this automation?
        </AlertDialogTitle>
        <AlertDialogDescription>
          {names(one.bot)} is no longer told this. To keep it for later, turn it
          off instead.
        </AlertDialogDescription>
        {failure && (
          <p role="alert" className="text-xs text-danger">
            {failure}
          </p>
        )}
        <div className="flex justify-end gap-2">
          <AlertDialogCancel disabled={working}>Cancel</AlertDialogCancel>
          <Button variant="destructive" onClick={confirm} disabled={working}>
            Remove
          </Button>
        </div>
      </AlertDialogContent>
    </AlertDialog>
  );
}

import { useState } from "react";

import { AskDialog } from "./AskDialog";
import { message } from "./message";
import { type Bot, type StopAnswer, StopMode } from "./place";
import type { Undoable } from "./Toast";

export function PauseDialog({
  bot,
  now,
  stop,
  close,
  paused,
  initial = StopMode.StopAfterCurrent,
}: {
  bot: Bot;
  now: number;
  stop: (mode: StopMode) => Promise<StopAnswer>;
  close: () => void;
  paused: (done: Undoable) => void;
  // The choice the dialog opens on.
  initial?: StopMode;
}) {
  const [mode, setMode] = useState<StopMode>(initial);
  const [working, setWorking] = useState(false);
  const [failure, setFailure] = useState<string>();
  const [tooOld, setTooOld] = useState(false);
  const confirm = () => {
    setWorking(true);
    setFailure(undefined);
    stop(mode).then(
      ({ afterCurrentUnsupported }) => {
        if (afterCurrentUnsupported) {
          setTooOld(true);
          setMode(StopMode.StopNow);
          setWorking(false);
          return;
        }
        const waits = mode === "after-current" && bot.activity.current;
        paused({
          name: bot.name,
          says: waits
            ? `${bot.name} will pause after this task`
            : `${bot.name} is paused`,
        });
        close();
      },
      (error: unknown) => {
        setFailure(message(error));
        setWorking(false);
      },
    );
  };
  return (
    <AskDialog
      bot={bot}
      now={now}
      title={`Pause ${bot.name}?`}
      action={mode === "now" ? "Pause now" : "Pause after this task"}
      working={working}
      failure={failure}
      confirm={confirm}
      close={close}
    >
      <fieldset disabled={working} className="flex flex-col gap-2">
        <legend className="sr-only">When to pause</legend>
        <Choice
          label="After this task"
          detail="Finishes the task, then takes no new work."
          checked={mode === "after-current"}
          disabled={tooOld}
          choose={() => setMode(StopMode.StopAfterCurrent)}
        />
        {tooOld && (
          <p role="alert" className="px-3 text-xs text-muted-foreground">
            Nothing was paused: the garam bot service on this PC is too old to
            pause after a task. You can pause now instead.
          </p>
        )}
        <Choice
          label="Now"
          detail="Stops mid-task. Work not yet saved or posted is lost."
          checked={mode === "now"}
          choose={() => setMode(StopMode.StopNow)}
        />
      </fieldset>
      <p className="text-xs text-muted-foreground">
        Messages sent to {bot.name} while paused wait in its inbox. You can
        start it again any time.
      </p>
    </AskDialog>
  );
}

function Choice({
  label,
  detail,
  checked,
  disabled,
  choose,
}: {
  label: string;
  detail: string;
  checked: boolean;
  disabled?: boolean;
  choose: () => void;
}) {
  return (
    <label className="flex gap-2.5 rounded-lg border px-3 py-2.5 has-checked:border-primary has-disabled:opacity-50">
      <input
        type="radio"
        name="when"
        checked={checked}
        disabled={disabled}
        onChange={choose}
        className="mt-1 accent-primary"
      />
      <span>
        <span className="block text-sm font-semibold">{label}</span>
        <span className="block text-xs text-muted-foreground">{detail}</span>
      </span>
    </label>
  );
}

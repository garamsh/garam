import { useState } from "react";

import { AskDialog } from "./AskDialog";
import { useT } from "../i18n";
import { message } from "../lib/message";
import { type Bot, type StopAnswer, StopMode } from "../core/place";
import type { Undoable } from "../components/Toast";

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
  const t = useT();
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
          icon: "pause",
          says: waits
            ? t("pause.willPause", { name: bot.name })
            : t("pause.isPaused", { name: bot.name }),
        });
        close();
      },
      (error: unknown) => {
        setFailure(message(error, t));
        setWorking(false);
      },
    );
  };
  return (
    <AskDialog
      bot={bot}
      now={now}
      title={t("pause.title", { name: bot.name })}
      action={mode === "now" ? t("pause.now") : t("pause.afterTask")}
      working={working}
      failure={failure}
      confirm={confirm}
      close={close}
    >
      <fieldset disabled={working} className="flex flex-col gap-2">
        <legend className="sr-only">{t("pause.when")}</legend>
        <Choice
          label={t("pause.afterLabel")}
          detail={t("pause.afterDetail")}
          checked={mode === "after-current"}
          disabled={tooOld}
          choose={() => setMode(StopMode.StopAfterCurrent)}
        />
        {tooOld && (
          <p role="alert" className="px-3 text-xs text-muted-foreground">
            {t("pause.tooOld")}
          </p>
        )}
        <Choice
          label={t("pause.nowLabel")}
          detail={t("pause.nowDetail")}
          checked={mode === "now"}
          choose={() => setMode(StopMode.StopNow)}
        />
      </fieldset>
      <p className="text-xs text-muted-foreground">
        {t("pause.note", { name: bot.name })}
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

import { useEffect, useState } from "react";

import { useT } from "../i18n";
import { message } from "../lib/message";
import type { Core } from "../core/place";

type Switch = Awaited<ReturnType<Core["botSwitch"]>>;

// Whether garam answers for a personal bot: on, or switched off so that
// it reaches nothing through garam. A bot garam holds none for shows no
// switch, and nothing is said with nobody signed in.
export function BotSwitch({
  core,
  bot,
}: {
  core: Pick<Core, "botSwitch" | "setBotOn">;
  bot: string;
}) {
  const t = useT();
  const [held, setHeld] = useState<Switch>();
  const [failure, setFailure] = useState<string>();
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    let live = true;
    setHeld(undefined);
    setFailure(undefined);
    core.botSwitch(bot).then(
      (one) => live && setHeld(one),
      (error: unknown) =>
        live &&
        setFailure(t("botSwitch.readFailed", { reason: message(error, t) })),
    );
    return () => {
      live = false;
    };
  }, [core, bot, t]);

  const choose = (on: boolean) => {
    if (saving) return;
    setFailure(undefined);
    setSaving(true);
    core.setBotOn(bot, on).then(
      (kept) => {
        setHeld(kept);
        setSaving(false);
      },
      (error: unknown) => {
        setFailure(t("botSwitch.failed", { reason: message(error, t) }));
        setSaving(false);
      },
    );
  };

  return (
    <div className="flex flex-col gap-1">
      {held?.declared && (
        <label className="flex items-center gap-2 text-sm">
          <input
            type="checkbox"
            role="switch"
            checked={held.on}
            disabled={saving}
            onChange={(event) => choose(event.target.checked)}
            className="accent-primary"
          />
          {t("botSwitch.on")}
        </label>
      )}
      {held && !held.declared && !held.signedOut && (
        <p className="text-xs text-muted-foreground">
          {t("botSwitch.undeclared")}
        </p>
      )}
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {failure}
        </p>
      )}
    </div>
  );
}

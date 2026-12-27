import { SettingsSwitch } from "@garam/design/settings/frame";
import { useEffect, useState } from "react";

import type { HubCore } from "../core/hub";
import { useT } from "../i18n";
import type { Word } from "../messages.en";
import { message } from "../lib/message";

type Waking = Awaited<ReturnType<HubCore["botWaking"]>>;

// What a bot that no message of the owner's other bots can wake says in
// place of the switch.
const BARRIERS: Record<string, { title: Word; why: Word }> = {
  registered: {
    title: "waking.registered",
    why: "waking.registeredWhy",
  },
  notIsolated: {
    title: "waking.notIsolated",
    why: "waking.notIsolatedWhy",
  },
};

// Whether the owner's other bots on this PC wake this one, which the
// owner alone turns off.
export function BotWaking({
  core,
  bot,
}: {
  core: Pick<HubCore, "botWaking" | "setBotWaking">;
  bot: string;
}) {
  const t = useT();
  const [held, setHeld] = useState<Waking>();
  const [failure, setFailure] = useState<string>();
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    let live = true;
    setHeld(undefined);
    setFailure(undefined);
    core.botWaking(bot).then(
      (one) => live && setHeld(one),
      (error: unknown) =>
        live &&
        setFailure(t("waking.readFailed", { reason: message(error, t) })),
    );
    return () => {
      live = false;
    };
  }, [core, bot, t]);

  const choose = (on: boolean) => {
    setSaving(true);
    setFailure(undefined);
    core.setBotWaking(bot, on).then(
      () => {
        setHeld({ barrier: "", on });
        setSaving(false);
      },
      (error: unknown) => {
        setFailure(t("waking.failed", { reason: message(error, t) }));
        setSaving(false);
      },
    );
  };

  const barrier = held && BARRIERS[held.barrier];
  return (
    <section aria-label={t("waking.label")} className="flex flex-col gap-2">
      <h4 className="text-sm font-semibold text-muted-foreground">
        {t("waking.label")}
      </h4>
      {held && (
        <div className="flex items-center justify-between gap-3 rounded-xl border bg-card px-4 py-3 text-sm">
          <div className="flex min-w-0 flex-col">
            <span className="font-semibold">
              {t(barrier ? barrier.title : "waking.bots")}
            </span>
            <span className="text-muted-foreground">
              {t(barrier ? barrier.why : "waking.botsWhy")}
            </span>
          </div>
          {!barrier && (
            <SettingsSwitch
              label={t("waking.bots")}
              checked={held.on}
              disabled={saving}
              onChange={choose}
            />
          )}
        </div>
      )}
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {failure}
        </p>
      )}
    </section>
  );
}

import { useHanded } from "@garam/design/hooks/use-handed";
import { Button } from "@garam/design/ui/button";
import { Textarea } from "@garam/design/ui/textarea";
import { useState, useCallback } from "react";

import { useDaemonRead } from "../lib/useDaemonRead";
import { Origin } from "../../bindings/github.com/garamsh/garam/bot/api/daemon/v1alpha1";
import { useT } from "../i18n";
import { message } from "../lib/message";
import type { Bot, BotSettings, Core } from "../core/place";

// The owner of the place's own Bot, the one the app may write.
const OWN = "cluster";

// The SOUL a bot runs on (its SOUL.md), the Bot's persona.soul, read
// and written through the place. The app's memory note, its
// persona.instructions, is kept as read and never shown here (bot ADR
// 0074 decision 6). Saving restarts a running bot.
export function BotInstructions({
  core,
  bot,
  changed,
}: {
  core: Core;
  bot: Bot;
  // The Bot was changed: the list is read again.
  changed: () => void;
}) {
  const { name } = bot;
  const t = useT();
  const [declared, setDeclared] = useState<BotSettings>();
  // Undefined until the person writes.
  const [written, setWritten] = useHanded<string | undefined>(
    `instructions ${name}`,
  );
  const [saving, setSaving] = useState(false);
  const [failure, setFailure] = useState<string>();

  const read = useCallback(
    (current: () => boolean) =>
      core.readBot(name).then(
        (bot) => {
          if (!current()) return;
          setDeclared(bot);
          setFailure(undefined);
        },
        (error: unknown) => {
          if (current())
            setFailure(
              t("instructions.readFailed", { reason: message(error, t) }),
            );
          return false;
        },
      ),
    [core, name],
  );
  useDaemonRead(read);

  const kept = declared?.settings.definition.soul;
  const text = written ?? kept ?? "";
  const writable =
    declared?.owner === OWN && declared.origin !== Origin.OriginFile;
  const save = () => {
    if (!declared) return;
    setSaving(true);
    setFailure(undefined);
    const { settings } = declared;
    const form = {
      ...settings,
      definition: { ...settings.definition, soul: text },
    };
    core.updateBot(name, form).then(
      () => {
        setDeclared({ ...declared, settings: form });
        // What was typed meanwhile stays.
        setWritten((now) => (now === text ? undefined : now));
        setSaving(false);
        changed();
      },
      (error: unknown) => {
        setSaving(false);
        setFailure(t("instructions.saveFailed", { reason: message(error, t) }));
      },
    );
  };

  return (
    <div className="flex flex-col gap-3">
      <p className="text-xs text-muted-foreground">
        {t("instructions.onThisPc")}
      </p>
      <Textarea
        aria-label={t("instructions.title")}
        value={text}
        onChange={(event) => setWritten(event.target.value)}
        readOnly={!writable}
        disabled={!declared}
        rows={14}
        className="font-mono text-sm"
      />
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {failure}
        </p>
      )}
      {writable && (
        <div className="flex items-center justify-end gap-3">
          {bot.stopping && !saving ? (
            <span className="text-xs text-muted-foreground">
              {t("instructions.pausing")}
            </span>
          ) : (
            !bot.stopped && (
              <span className="text-xs text-muted-foreground">
                {t("instructions.waits")}
              </span>
            )
          )}
          <Button
            onClick={save}
            disabled={saving || text === kept || (bot.stopping && !saving)}
          >
            {saving ? t("instructions.saving") : t("instructions.save")}
          </Button>
        </div>
      )}
    </div>
  );
}

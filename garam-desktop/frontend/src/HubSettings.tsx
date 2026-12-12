import { Button } from "@garam/design/ui/button";
import { Input } from "@garam/design/ui/input";
import { useCallback, useEffect, useState } from "react";

import type { HubCore, Settings } from "./hub";
import { useT } from "./i18n";
import { message } from "./message";
import type { Word } from "./messages.en";

const LIMITS = [
  ["mailsPerHour", "hub.mailsPerHour"],
  ["wakeDepth", "hub.wakeDepth"],
  ["wakes", "hub.wakes"],
] as const satisfies readonly (readonly [string, Word])[];

type Draft = { botToBot: boolean } & Record<(typeof LIMITS)[number][0], string>;

const draftOf = (settings: Settings): Draft => ({
  botToBot: settings.botToBot,
  mailsPerHour: String(settings.mailsPerHour),
  wakeDepth: String(settings.wakeDepth),
  wakes: String(settings.wakes),
});

// The owner's settings: the bot-to-bot switch and the limits.
export function HubSettings({ core }: { core: HubCore }) {
  const t = useT();
  // Absent until the core answers.
  const [draft, setDraft] = useState<Draft>();
  const [readFailure, setReadFailure] = useState<string>();
  const [saving, setSaving] = useState(false);
  const [saved, setSaved] = useState(false);
  const [failure, setFailure] = useState<string>();

  const read = useCallback(() => {
    setReadFailure(undefined);
    core.settings().then(
      (settings) => setDraft(draftOf(settings)),
      (error) => setReadFailure(message(error)),
    );
  }, [core]);
  useEffect(read, [read]);

  const change = (over: Partial<Draft>) => {
    setSaved(false);
    setDraft((now) => now && { ...now, ...over });
  };
  // An empty field is no limit of zero.
  const whole = draft && LIMITS.every(([key]) => /^\d+$/.test(draft[key]));

  const save = (event: React.FormEvent) => {
    event.preventDefault();
    if (!draft || !whole) return;
    setSaving(true);
    setSaved(false);
    setFailure(undefined);
    core
      .setSettings({
        botToBot: draft.botToBot,
        mailsPerHour: Number(draft.mailsPerHour),
        wakeDepth: Number(draft.wakeDepth),
        wakes: Number(draft.wakes),
      })
      .then(
        () => setSaved(true),
        (error) =>
          setFailure(t("hub.saveFailed", { reason: message(error) })),
      )
      .finally(() => setSaving(false));
  };

  return (
    <form onSubmit={save} className="flex flex-col gap-4 pt-2">
      <h1 className="text-2xl font-bold tracking-tight">
        {t("hub.title")}
      </h1>
      {readFailure && (
        <div className="flex flex-col items-start gap-2">
          <p role="alert" className="text-xs text-danger">
            {t("hub.unreadable", { reason: readFailure })}
          </p>
          <Button type="button" variant="outline" onClick={read}>
            {t("hub.tryAgain")}
          </Button>
        </div>
      )}
      {draft && (
        // Nothing changes under a save on its way.
        <fieldset disabled={saving} className="flex flex-col gap-4">
          <label className="flex items-center gap-2 text-sm font-medium">
            <input
              type="checkbox"
              checked={draft.botToBot}
              onChange={(event) => change({ botToBot: event.target.checked })}
              className="size-4 accent-primary"
            />
            {t("hub.allow")}
          </label>
          {LIMITS.map(([key, label]) => (
            <label
              key={key}
              className="flex flex-col gap-1.5 text-sm font-medium"
            >
              {t(label)}
              <Input
                type="number"
                min={0}
                step={1}
                value={draft[key]}
                onChange={(event) => change({ [key]: event.target.value })}
                className="font-normal"
              />
            </label>
          ))}
          {failure && (
            <p role="alert" className="text-xs text-danger">
              {failure}
            </p>
          )}
          <div className="flex items-center justify-end gap-3">
            {saved && (
              <span role="status" className="text-xs text-muted-foreground">
                {t("hub.saved")}
              </span>
            )}
            <Button type="submit" disabled={!whole}>
              {t("hub.save")}
            </Button>
          </div>
        </fieldset>
      )}
    </form>
  );
}

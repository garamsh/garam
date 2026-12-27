import { useHanded } from "@garam/design/hooks/use-handed";
import { Button } from "@garam/design/ui/button";
import { Input } from "@garam/design/ui/input";
import {
  SettingsGroup,
  SettingsRow,
  SettingsSection,
} from "@garam/design/settings/frame";
import { useUnsaved } from "@garam/design/settings/unsaved";
import { useCallback, useEffect, useState } from "react";

import type { HubCore, Settings } from "../core/hub";
import { useT } from "../i18n";
import { message } from "../lib/message";
import type { Word } from "../messages.en";

const LIMITS = [
  ["mailsPerHour", "hub.mailsPerHour"],
  ["wakeDepth", "hub.wakeDepth"],
  ["wakes", "hub.wakes"],
] as const satisfies readonly (readonly [string, Word])[];

type Draft = Record<(typeof LIMITS)[number][0], string>;

const draftOf = (settings: Settings): Draft => ({
  mailsPerHour: String(settings.mailsPerHour),
  wakeDepth: String(settings.wakeDepth),
  wakes: String(settings.wakes),
});

// The owner's settings: the limits.
export function HubSettings({ core }: { core: HubCore }) {
  const t = useT();
  // Absent until the core answers.
  const [draft, setDraft] = useHanded<Draft>("hub.draft");
  const [readFailure, setReadFailure] = useState<string>();
  const [saving, setSaving] = useState(false);
  const [saved, setSaved] = useState(false);
  const [failure, setFailure] = useState<string>();
  const [unsaved, setUnsaved] = useState(false);
  useUnsaved(unsaved);

  const read = useCallback(() => {
    setReadFailure(undefined);
    core.settings().then(
      (settings) => setDraft((now) => now ?? draftOf(settings)),
      (error) => setReadFailure(message(error)),
    );
  }, [core]);
  useEffect(read, [read]);

  const change = (over: Partial<Draft>) => {
    setSaved(false);
    setUnsaved(true);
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
        mailsPerHour: Number(draft.mailsPerHour),
        wakeDepth: Number(draft.wakeDepth),
        wakes: Number(draft.wakes),
      })
      .then(
        () => {
          setSaved(true);
          setUnsaved(false);
        },
        (error) => setFailure(t("hub.saveFailed", { reason: message(error) })),
      )
      .finally(() => setSaving(false));
  };

  return (
    <form onSubmit={save}>
      <SettingsSection id="limits" title={t("hub.title")}>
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
          <fieldset disabled={saving} className="flex flex-col gap-3">
            <SettingsGroup>
              {LIMITS.map(([key, label]) => (
                <SettingsRow key={key} title={t(label)}>
                  <Input
                    type="number"
                    min={0}
                    step={1}
                    aria-label={t(label)}
                    value={draft[key]}
                    onChange={(event) => change({ [key]: event.target.value })}
                    className="w-28"
                  />
                </SettingsRow>
              ))}
            </SettingsGroup>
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
      </SettingsSection>
    </form>
  );
}

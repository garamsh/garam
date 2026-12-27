import { useHanded } from "@garam/design/hooks/use-handed";
import { Button } from "@garam/design/ui/button";
import { Textarea } from "@garam/design/ui/textarea";
import { useId, useState, useCallback } from "react";

import { useDaemonRead } from "../lib/useDaemonRead";
import { useT } from "../i18n";
import { message } from "../lib/message";
import type { BotSettings, Core } from "../core/place";

// The browser target's settings entry, which a plugin's install adds:
// whether the bot's browser is on, and the hosts it may open, one on a
// line. Where an organization narrowed the target, a save keeps it
// narrowed: the core writes the owner's hosts and declares the daemon
// the narrowed ones.
export function BotScreenSetting({
  core,
  bot,
  changed,
}: {
  core: Pick<Core, "readBot" | "updateBot">;
  bot: string;
  changed: () => void;
}) {
  const t = useT();
  const [declared, setDeclared] = useState<BotSettings>();
  // What the person changed of it and did not save.
  const [changes, setChanges] = useHanded<{
    enabled?: boolean;
    hosts?: string;
  }>(`screen ${bot}`, {});
  const enabled =
    changes.enabled ?? declared?.settings.screen?.enabled ?? false;
  const hosts =
    changes.hosts ?? (declared?.settings.screen?.hosts ?? []).join("\n");
  const [saving, setSaving] = useState(false);
  const [saved, setSaved] = useState(false);
  const [failure, setFailure] = useState<string>();
  const switchId = useId();
  const hostsId = useId();

  const read = useCallback(
    (current: () => boolean) =>
      core.readBot(bot).then(
        (found) => {
          if (!current()) return;
          setDeclared(found);
          setFailure(undefined);
        },
        (error: unknown) => {
          if (current())
            setFailure(
              t("screen.settingReadFailed", { reason: message(error, t) }),
            );
          return false;
        },
      ),
    [core, bot],
  );
  useDaemonRead(read);

  const save = () => {
    if (!declared) return;
    setSaving(true);
    setSaved(false);
    setFailure(undefined);
    const form = {
      ...declared.settings,
      screen: {
        enabled,
        hosts: hosts
          .split("\n")
          .map((line) => line.trim())
          .filter((line) => line !== ""),
      },
    };
    core.updateBot(bot, form).then(
      () => {
        setDeclared({ ...declared, settings: form });
        setSaving(false);
        setSaved(true);
        changed();
      },
      (error: unknown) => {
        setSaving(false);
        setFailure(
          t("screen.settingSaveFailed", { reason: message(error, t) }),
        );
      },
    );
  };

  return (
    <div className="flex flex-col gap-3">
      <p className="text-xs text-muted-foreground">{t("screen.settingHint")}</p>
      <label htmlFor={switchId} className="flex items-center gap-2 text-sm">
        <input
          id={switchId}
          type="checkbox"
          checked={enabled}
          disabled={!declared}
          onChange={(event) =>
            setChanges((now) => ({ ...now, enabled: event.target.checked }))
          }
        />
        {t("screen.enabled")}
      </label>
      <label htmlFor={hostsId} className="text-sm font-semibold">
        {t("screen.hosts")}
      </label>
      <Textarea
        id={hostsId}
        value={hosts}
        disabled={!declared}
        placeholder="news.example"
        onChange={(event) =>
          setChanges((now) => ({ ...now, hosts: event.target.value }))
        }
      />
      <div>
        <Button size="sm" disabled={!declared || saving} onClick={save}>
          {t("screen.save")}
        </Button>
      </div>
      {saved && (
        <p role="status" className="text-xs text-muted-foreground">
          {t("screen.saved")}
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

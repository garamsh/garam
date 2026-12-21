import { Button } from "@garam/design/ui/button";
import { Textarea } from "@garam/design/ui/textarea";
import { useEffect, useId, useState } from "react";

import { useT } from "./i18n";
import { message } from "./message";
import type { BotSettings, Core } from "./place";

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
  const [enabled, setEnabled] = useState(false);
  const [hosts, setHosts] = useState("");
  const [saving, setSaving] = useState(false);
  const [saved, setSaved] = useState(false);
  const [failure, setFailure] = useState<string>();
  const switchId = useId();
  const hostsId = useId();

  useEffect(() => {
    core.readBot(bot).then(
      (read) => {
        setDeclared(read);
        setEnabled(read.settings.screen?.enabled ?? false);
        setHosts((read.settings.screen?.hosts ?? []).join("\n"));
      },
      (error: unknown) =>
        setFailure(
          t("screen.settingReadFailed", { reason: message(error, t) }),
        ),
    );
  }, [core, bot]);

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
          onChange={(event) => setEnabled(event.target.checked)}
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
        onChange={(event) => setHosts(event.target.value)}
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

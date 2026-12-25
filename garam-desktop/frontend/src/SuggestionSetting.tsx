import { useEffect, useId, useState } from "react";

import type { HubCore } from "./hub";
import { useT } from "./i18n";
import { message } from "./message";

// Whether a bot on the engine says what the owner might say next: of
// the engines only Claude Code does (bot ADR 0118).
export function suggests(engine: string | undefined): boolean {
  return engine === "claude-code";
}

// Whether the bot's answers come with what the owner might say next, on
// unless turned off (ADR-0424). This PC keeps it of its own bots and
// garam of a cluster's.
export function SuggestionSetting({
  core,
  bot,
}: {
  core: Pick<HubCore, "suggestions" | "setSuggestions">;
  bot: string;
}) {
  const t = useT();
  const [on, setOn] = useState<boolean>();
  const [failure, setFailure] = useState<string>();
  const hint = useId();

  useEffect(() => {
    core.suggestions(bot).then(setOn, (error: unknown) => {
      setFailure(t("suggestions.readFailed", { reason: message(error) }));
    });
  }, [core, bot]);

  const choose = (next: boolean) => {
    setFailure(undefined);
    setOn(next);
    core.setSuggestions(bot, next).catch((error: unknown) => {
      setOn(!next);
      setFailure(t("suggestions.saveFailed", { reason: message(error) }));
    });
  };

  return (
    <div className="flex flex-col gap-1">
      <label className="flex items-center gap-2 text-sm">
        <input
          type="checkbox"
          checked={on ?? false}
          disabled={on === undefined}
          aria-describedby={hint}
          onChange={(event) => choose(event.target.checked)}
        />
        {t("suggestions.label")}
      </label>
      <p id={hint} className="text-xs text-muted-foreground">
        {t("suggestions.hint")}
      </p>
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {failure}
        </p>
      )}
    </div>
  );
}

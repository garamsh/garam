import { useCallback } from "react";

import { useT } from "./i18n";
import { type Core, MemoryState } from "./place";
import { usePolled } from "./usePolled";

// What the bot remembers: the lines of its memory index, which the bot
// keeps and the owner reads.
export function BotMemory({ core, bot }: { core: Core; bot: string }) {
  const t = useT();
  const read = useCallback(() => core.memory(bot), [core, bot]);
  const { data, failure } = usePolled(read);
  const lines = data?.lines ?? [];
  return (
    <div className="flex flex-col gap-2">
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {t("settings.memoryFailed", { reason: failure })}
        </p>
      )}
      {data && data.state !== MemoryState.MemoryRead && (
        <p role="alert" className="text-xs text-danger">
          {t("settings.memoryFailed", {
            reason: data.detail ?? data.state,
          })}
        </p>
      )}
      {data?.state === MemoryState.MemoryRead && lines.length === 0 && (
        <p className="text-sm text-muted-foreground">
          {t("settings.memoryNone")}
        </p>
      )}
      {lines.length > 0 && (
        <ul
          aria-label={t("settings.memory")}
          className="flex flex-col gap-1.5 text-[13px]"
        >
          {lines.map((line) => (
            <li key={line.number} className="[overflow-wrap:anywhere]">
              {line.text}
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}

import { Button } from "@garam/design/ui/button";
import { useCallback, useState } from "react";

import { useT } from "../i18n";
import { message } from "../lib/message";
import { type Core, MemoryState } from "../core/place";
import { usePolled } from "../lib/usePolled";

// What the bot remembers: the lines of its memory index, which the bot
// keeps and the owner reads and may forget one of.
export function BotMemory({ core, bot }: { core: Core; bot: string }) {
  const t = useT();
  const read = useCallback(() => core.memory(bot), [core, bot]);
  const { data, failure, refresh } = usePolled(read);
  const [forgetFailure, setForgetFailure] = useState<string>();
  const lines = data?.lines ?? [];
  const forget = (number: number, text: string) => {
    setForgetFailure(undefined);
    core.forgetMemory(bot, data?.file ?? "", number, text).then(
      (result) => {
        if (result.state !== MemoryState.MemoryDone) {
          setForgetFailure(
            t("settings.memoryForgetFailed", { reason: why(result.state) }),
          );
        }
        refresh();
      },
      (error: unknown) =>
        setForgetFailure(
          t("settings.memoryForgetFailed", { reason: message(error, t) }),
        ),
    );
  };
  // The words of a state the memory could not be read or changed in.
  const why = (state: MemoryState) =>
    t(`settings.memoryState.${state}` as "settings.memoryState.noHome");
  return (
    <div className="flex flex-col gap-2">
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {t("settings.memoryFailed", { reason: failure })}
        </p>
      )}
      {data && data.state !== MemoryState.MemoryRead && (
        <p role="alert" className="text-xs text-danger">
          {t("settings.memoryFailed", { reason: why(data.state) })}
        </p>
      )}
      {forgetFailure && (
        <p role="alert" className="text-xs text-danger">
          {forgetFailure}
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
            <li key={line.number} className="flex items-start gap-2">
              <span className="min-w-0 flex-1 [overflow-wrap:anywhere]">
                {line.text}
              </span>
              <Button
                variant="ghost"
                size="sm"
                aria-label={`${t("settings.memoryForget")}: ${line.text}`}
                onClick={() => forget(line.number, line.text)}
              >
                {t("settings.memoryForget")}
              </Button>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}

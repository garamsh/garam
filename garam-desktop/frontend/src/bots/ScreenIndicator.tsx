import { Button } from "@garam/design/ui/button";
import { useCallback, useLayoutEffect, useState } from "react";

import { useT } from "../i18n";
import { useBotsHere } from "../lib/platform";
import { message } from "../lib/message";
import type { Core } from "../core/place";
import { usePolled } from "../lib/usePolled";

type IndicatorCore = Pick<Core, "screenActivity" | "stopScreens">;

// The mark every screen of the app carries while a bot operates a
// screen on this PC, the owner holds one or a watch looks at one, with
// the instant stop: one press takes over every screen a bot operates,
// which ends the bot's call at once (garam ADR 0366, bot ADR 0106).
export function ScreenIndicator({ core }: { core: IndicatorCore }) {
  const t = useT();
  // Where no bot runs, none operates a screen.
  const botsHere = useBotsHere();
  const read = useCallback(
    async () => (botsHere ? await core.screenActivity() : []),
    [core, botsHere],
  );
  const { data, refresh } = usePolled(read);
  const [failure, setFailure] = useState<string>();
  const operating = data?.some((a) => a.running && !a.held) ?? false;

  const stop = useCallback(() => {
    setFailure(undefined);
    core.stopScreens().then(refresh, (error: unknown) => {
      setFailure(t("screen.stopFailed", { reason: message(error, t) }));
      refresh();
    });
  }, [core, refresh, t]);

  // The stop key works wherever the person is in the app, from the moment
  // the mark says a bot operates: it is taken before the mark is painted.
  useLayoutEffect(() => {
    if (!operating) return;
    const press = (event: KeyboardEvent) => {
      if (
        (event.ctrlKey || event.metaKey) &&
        event.shiftKey &&
        !event.altKey &&
        event.code === "Period"
      ) {
        event.preventDefault();
        stop();
      }
    };
    window.addEventListener("keydown", press);
    return () => window.removeEventListener("keydown", press);
  }, [operating, stop]);

  if (!data?.length) return null;
  return (
    <div
      role="status"
      className="flex items-center gap-3 border-b border-warning/40 bg-warning/15 px-4 py-1.5 text-sm"
    >
      <ul className="flex min-w-0 flex-1 flex-wrap gap-x-4">
        {data.map((a) => (
          <li key={`${a.bot}/${a.target}`} className="truncate">
            {a.held
              ? t("screen.indicator.held", { bot: a.bot })
              : a.running
                ? t("screen.indicator.operating", { bot: a.bot })
                : t("screen.indicator.watched", { bot: a.bot })}
          </li>
        ))}
      </ul>
      {failure && (
        <span role="alert" className="text-xs text-danger">
          {failure}
        </span>
      )}
      {operating && (
        <Button
          size="sm"
          variant="destructive"
          title={t("screen.stopHint")}
          onClick={stop}
        >
          {t("screen.stop")}
        </Button>
      )}
    </div>
  );
}

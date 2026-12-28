import { SettingsSwitch } from "@garam/design/settings/frame";
import { Button } from "@garam/design/ui/button";
import { CirclePauseIcon, TriangleAlertIcon } from "lucide-react";
import { useState } from "react";

import type { HubCore } from "../core/hub";
import { useT } from "../i18n";
import { message } from "../lib/message";
import { usePolled } from "../lib/usePolled";

// The owner's one switch over what starts by itself (ADR-0450 decision
// 23), as its switch and what it has to say. It draws where the core says
// the switch stands, which another window may have turned.
export function useStopAll(
  core: Pick<HubCore, "stopSwitch" | "setStopSwitch">,
) {
  const t = useT();
  const { data, failure, refresh } = usePolled(core.stopSwitch);
  // What the switch is being turned to, until the core answers.
  const [turning, setTurning] = useState<boolean>();
  const [unturned, setUnturned] = useState<string>();

  const turn = (on: boolean) => {
    setTurning(on);
    setUnturned(undefined);
    core
      .setStopSwitch(on)
      .catch((error: unknown) =>
        setUnturned(
          t(on ? "stopSwitch.stopFailed" : "stopSwitch.startFailed", {
            reason: message(error, t),
          }),
        ),
      )
      // The answer is read at once, before the switch is let go.
      .then(refresh)
      .finally(() => setTurning(undefined));
  };

  // Stops are sent after the core has kept the switch on.
  const stopping = turning === true;
  const on = stopping || !!data?.on;

  return {
    on: !!data?.on,
    control: (
      <div
        data-setting="stop-switch"
        tabIndex={-1}
        className="flex items-center gap-2.5 rounded-md text-sm font-medium"
      >
        {stopping && (
          <span
            aria-hidden
            className="size-3.5 shrink-0 animate-spin rounded-full border-2 border-input border-t-foreground motion-reduce:animate-none"
          />
        )}
        {t("stopSwitch.section")}
        <SettingsSwitch
          label={t("stopSwitch.section")}
          checked={on}
          disabled={!data || turning !== undefined}
          onChange={turn}
        />
      </div>
    ),
    notices: (
      <>
        {on && (
          <p
            role="status"
            className="flex items-center gap-3 rounded-lg bg-muted px-4 py-3 text-sm"
          >
            <CirclePauseIcon
              aria-hidden
              className="size-4 shrink-0 text-muted-foreground"
            />
            {t(stopping ? "stopSwitch.stopping" : "stopSwitch.stopped")}
          </p>
        )}
        {(unturned || (!data && failure)) && (
          <div
            role="alert"
            className="flex flex-wrap items-center gap-3 rounded-lg bg-danger/8 px-4 py-2 text-sm"
          >
            <TriangleAlertIcon
              aria-hidden
              className="size-4 shrink-0 text-danger"
            />
            <p className="min-w-0 flex-1">
              {unturned ?? t("stopSwitch.unread", { reason: failure! })}
            </p>
            {!unturned && (
              <Button type="button" variant="outline" onClick={refresh}>
                {t("hub.tryAgain")}
              </Button>
            )}
          </div>
        )}
      </>
    ),
  };
}

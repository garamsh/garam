import {
  SettingsButton,
  SettingsFailure,
  SettingsGroup,
  SettingsRow,
  SettingsSection,
  SettingsSwitch,
} from "@garam/design/settings/frame";
import { useState } from "react";

import type { HubCore } from "../core/hub";
import { useT } from "../i18n";
import { message } from "../lib/message";
import { usePolled } from "../lib/usePolled";

// The owner's one switch over what starts by itself (ADR-0450 decision
// 23). It draws where the core says the switch stands, which another
// window may have turned.
export function StopSwitch({ core }: { core: HubCore }) {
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
  const checked = stopping || !!data?.on;

  return (
    <SettingsSection title={t("stopSwitch.section")}>
      <div className="flex flex-col gap-2">
        {data ? (
          <SettingsGroup>
            <SettingsRow
              id="stop-switch"
              title={t("prefs.stopSwitch")}
              detail={
                <span aria-live="polite">
                  {t(
                    stopping
                      ? "stopSwitch.stopping"
                      : data.on
                        ? "stopSwitch.stopped"
                        : "stopSwitch.detail",
                  )}
                </span>
              }
              wrap
            >
              {stopping && (
                <span
                  aria-hidden
                  className="size-3.5 shrink-0 animate-spin rounded-full border-2 border-input border-t-foreground motion-reduce:animate-none"
                />
              )}
              <SettingsSwitch
                label={t("prefs.stopSwitch")}
                checked={checked}
                disabled={turning !== undefined}
                onChange={turn}
              />
            </SettingsRow>
          </SettingsGroup>
        ) : (
          failure && (
            <div
              data-setting="stop-switch"
              tabIndex={-1}
              className="flex flex-col items-start gap-3"
            >
              <SettingsFailure>
                {t("stopSwitch.unread", { reason: failure })}
              </SettingsFailure>
              <SettingsButton onClick={refresh}>
                {t("hub.tryAgain")}
              </SettingsButton>
            </div>
          )
        )}
        {unturned && <SettingsFailure>{unturned}</SettingsFailure>}
      </div>
    </SettingsSection>
  );
}

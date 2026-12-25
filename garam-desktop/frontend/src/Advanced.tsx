import {
  SettingsButton,
  SettingsGroup,
  SettingsRow,
  SettingsSection,
  SettingsSwitch,
} from "@garam/design/settings/frame";

import { DaemonSection } from "./DaemonSection";
import { useT } from "./i18n";
import { LeftFolders } from "./LeftFolders";
import type { Core } from "./place";
import { useUpdates } from "./updates";

// Settings › Advanced, its updates: whether the app looks for a newer
// release, and what it found.
export function Advanced({
  core,
}: {
  core: Pick<
    Core,
    | "openLink"
    | "daemonStatus"
    | "startService"
    | "setDeveloperMode"
    | "leftFolders"
    | "leftFolderSize"
    | "removeLeftFolders"
  >;
}) {
  const t = useT();
  const { checks, setChecks, checked, checkNow } = useUpdates();
  const found = checked?.state === "found" ? checked.update : undefined;
  const status =
    checked?.state === "checking"
      ? t("advanced.checking")
      : found && !found.current
        ? t("advanced.devBuild")
        : found?.current && !found.available
          ? t("advanced.newest", { version: found.current })
          : found?.available
            ? t("advanced.available", {
                latest: found.latest,
                current: found.current,
              })
            : undefined;
  return (
    <div className="flex flex-col gap-8">
      <SettingsSection title={t("advanced.updates")}>
        <SettingsGroup>
          <SettingsRow id="updates" title={t("advanced.checks")}>
            <SettingsSwitch
              label={t("advanced.checks")}
              checked={checks}
              onChange={setChecks}
            />
          </SettingsRow>
          {checks && (
            <SettingsRow
              title={
                <div aria-live="polite">
                  {status && <p role="status">{status}</p>}
                  {checked?.state === "failed" && (
                    <p role="alert" className="text-xs text-danger">
                      {t("advanced.checkFailed", { reason: checked.reason })}
                    </p>
                  )}
                </div>
              }
              detail={
                found?.available &&
                t(found.viaSystem ? "update.system" : "update.verify")
              }
              wrap
            >
              <div className="flex gap-2">
                {found?.available && !found.viaSystem && (
                  <SettingsButton
                    variant="default"
                    onClick={() => core.openLink(found.downloadUrl)}
                  >
                    {t("advanced.download")}
                  </SettingsButton>
                )}
                <SettingsButton
                  disabled={checked?.state === "checking"}
                  onClick={() => checkNow()}
                >
                  {t("advanced.checkNow")}
                </SettingsButton>
              </div>
            </SettingsRow>
          )}
        </SettingsGroup>
      </SettingsSection>
      <DaemonSection core={core} />
      <LeftFolders core={core} />
    </div>
  );
}

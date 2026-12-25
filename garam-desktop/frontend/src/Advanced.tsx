import {
  SettingsButton,
  SettingsGroup,
  SettingsRow,
  SettingsSection,
  SettingsSwitch,
} from "@garam/design/settings/frame";

import { DaemonSection } from "./DaemonSection";
import { useFormat, useT } from "./i18n";
import { LeftFolders } from "./LeftFolders";
import type { Core } from "./place";
import { packageWhy, useReady } from "./UpdateNotice";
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
  const { checks, setChecks, checked, checkNow, prepared, wentBack, tryAgain } =
    useUpdates();
  const found = checked?.state === "found" ? checked.update : undefined;
  const fromPackage =
    !prepared || (prepared.state === "done" && !!packageWhy(prepared.update));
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
          {wentBack && (
            <SettingsRow
              title={t("update.wentBack", { version: wentBack.from })}
              detail={
                (wentBack.again || wentBack.failed) && (
                  <>
                    {wentBack.again && <p>{t("update.turnedOn")}</p>}
                    {wentBack.failed && (
                      <p role="alert" className="text-danger">
                        {t("update.failed", { reason: wentBack.failed })}
                      </p>
                    )}
                  </>
                )
              }
              wrap
            >
              {!wentBack.again && (
                <SettingsButton onClick={tryAgain}>
                  {t("update.tryAgain")}
                </SettingsButton>
              )}
            </SettingsRow>
          )}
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
                found?.available && (
                  <div aria-live="polite" className="flex flex-col gap-1">
                    <Brought />
                    {fromPackage && (
                      <p>
                        {t(found.viaSystem ? "update.system" : "update.verify")}
                      </p>
                    )}
                  </div>
                )
              }
              wrap
            >
              <div className="flex gap-2">
                {found?.available && fromPackage && !found.viaSystem && (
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

// The version the app brought by itself, or why it brought none.
function Brought() {
  const t = useT();
  const format = useFormat();
  const ready = useReady();
  const { checked, prepared, turnOn, turnOnFailed } = useUpdates();
  if (!prepared || checked?.state !== "found") return null;
  if (prepared.state === "preparing") return <p>{t("update.preparing")}</p>;
  if (prepared.state === "failed")
    return (
      <p role="alert" className="text-danger">
        {t("update.failed", { reason: prepared.reason })}
      </p>
    );
  const { update } = prepared;
  const reason = packageWhy(update);
  if (reason) return <p>{t(reason)}</p>;
  if (!update.version) return <p>{t("update.undone")}</p>;
  return (
    <>
      <p>
        {t("update.ready", { version: update.version })} {ready(update)}
      </p>
      <p>
        {t("update.currentSigned", {
          version: checked.update.current,
          date: format.date(checked.update.currentDate, {
            dateStyle: "medium",
          }),
        })}
      </p>
      {!update.turnedOn && (
        <SettingsButton className="self-start" onClick={turnOn}>
          {t("update.turnOn")}
        </SettingsButton>
      )}
      {turnOnFailed && (
        <p role="alert" className="text-danger">
          {t("update.failed", { reason: turnOnFailed })}
        </p>
      )}
    </>
  );
}

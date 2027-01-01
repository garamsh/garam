import { useState } from "react";

import {
  SettingsButton,
  SettingsGroup,
  SettingsRow,
  SettingsSection,
  SettingsSwitch,
} from "@garam/design/settings/frame";

import { DaemonSection } from "./DaemonSection";
import { useFormat, useT } from "../i18n";
import { useBotsHere, usePlatform } from "../lib/platform";
import { LinuxRows } from "../linux/LinuxRows";
import { useHasLinux } from "../linux/useLinux";
import { message } from "../lib/message";
import { LeftFolders } from "./LeftFolders";
import type { Core } from "../core/place";
import type { Word } from "../messages.en";
import { packageHow, packageWhy, useChanging, useReady } from "./UpdateNotice";
import { useUpdates, type WentBackNow } from "./updates";
import { useVersionChange } from "./VersionChange";

// Settings › Advanced, its updates: whether the app looks for a newer
// release, and what it found.
export function Advanced({
  core,
}: {
  core: Pick<
    Core,
    | "openLink"
    | "daemonStatus"
    | "participants"
    | "startService"
    | "setBotsMemory"
    | "earlierMode"
    | "endEarlierMode"
    | "turnIsolationOffAll"
    | "previewIsolationOff"
    | "readBot"
    | "automationRows"
    | "listBots"
    | "linux"
    | "leftFolders"
    | "leftFolderSize"
    | "removeLeftFolders"
  >;
}) {
  const t = useT();
  const botsHere = useBotsHere();
  const { botsApart } = usePlatform();
  // A Mac whose bots are to be in a separate space, or are.
  const hasLinux = useHasLinux();
  // garam.sh's releases are Linux packages: elsewhere there is nothing to
  // check or to say but the version that runs.
  const packaged = usePlatform().os === "linux";
  const { checks, setChecks, checked, checkNow, prepared, app, daemon } =
    useUpdates();
  const [starts, setStarts] = useState(0);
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
          <WentBackRow
            of={app}
            title="update.wentBack"
            again="update.turnedOn"
          />
          {botsHere && !botsApart && (
            <WentBackRow
              of={daemon}
              title="update.daemonWentBack"
              again="update.daemonAgain"
            />
          )}
          {!packaged && found && (
            <SettingsRow
              id="updates"
              title={
                found.current
                  ? t("advanced.daemonVersion", { version: found.current })
                  : t("advanced.devBuild")
              }
            />
          )}
          {packaged && (
            <>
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
                          {t("advanced.checkFailed", {
                            reason: message(checked.reason, t),
                          })}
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
                            {t(
                              packageHow(found) === "update.install"
                                ? "update.verify"
                                : packageHow(found),
                            )}
                          </p>
                        )}
                      </div>
                    )
                  }
                  wrap
                >
                  <div className="flex gap-2">
                    {found?.available &&
                      fromPackage &&
                      packageHow(found) === "update.install" && (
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
            </>
          )}
        </SettingsGroup>
      </SettingsSection>
      {!botsHere && hasLinux && core.linux && (
        <SettingsSection title={t("advanced.daemon")}>
          <SettingsGroup>
            <LinuxRows port={core.linux} />
          </SettingsGroup>
        </SettingsSection>
      )}
      {botsHere && (
        <>
          <DaemonSection core={core} started={() => setStarts((n) => n + 1)} />
          <LeftFolders core={core} starts={starts} />
        </>
      )}
    </div>
  );
}

// A version that did not start here, and the way to try it again.
function WentBackRow({
  of: { back, tryAgain },
  title,
  again,
}: {
  of: WentBackNow;
  title: Word;
  again: Word;
}) {
  const t = useT();
  if (!back) return null;
  return (
    <SettingsRow
      title={t(title, { version: back.from })}
      detail={
        (back.again || back.failed) && (
          <>
            {back.again && <p>{t(again)}</p>}
            {back.failed && (
              <p role="alert" className="text-danger">
                {t("update.failed", { reason: message(back.failed, t) })}
              </p>
            )}
          </>
        )
      }
      wrap
    >
      {!back.again && (
        <SettingsButton onClick={tryAgain}>
          {t("update.tryAgain")}
        </SettingsButton>
      )}
    </SettingsRow>
  );
}

// The version the app brought by itself, or why it brought none.
function Brought() {
  const t = useT();
  const format = useFormat();
  const ready = useReady("date");
  const { checked, prepared } = useUpdates();
  const { changing, change } = useVersionChange();
  const says = useChanging();
  if (!prepared || checked?.state !== "found") return null;
  if (prepared.state === "preparing") return <p>{t("update.preparing")}</p>;
  if (prepared.state === "failed")
    return (
      <p role="alert" className="text-danger">
        {t("update.failed", { reason: message(prepared.reason, t) })}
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
      <SettingsButton
        className="self-start"
        disabled={changing.at !== "none"}
        onClick={() => change(update.version, update.asksPassword)}
      >
        {t("update.turnOn")}
      </SettingsButton>
      {says && (
        <p
          role={changing.at === "none" ? "alert" : "status"}
          className={changing.at === "none" ? "text-danger" : undefined}
        >
          {says}
        </p>
      )}
    </>
  );
}

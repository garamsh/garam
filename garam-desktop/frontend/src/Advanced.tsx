import { Button } from "@garam/design/ui/button";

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
  return (
    <section className="flex flex-col gap-4 pt-2">
      <h2 className="text-lg font-semibold">{t("advanced.updates")}</h2>
      {wentBack && (
        <>
          <p className="max-w-prose text-sm">
            {t("update.wentBack", { version: wentBack.from })}{" "}
            {wentBack.again && t("update.turnedOn")}
          </p>
          {!wentBack.again && (
            <Button onClick={tryAgain}>{t("update.tryAgain")}</Button>
          )}
          {wentBack.failed && (
            <p role="alert" className="text-xs text-danger">
              {t("update.failed", { reason: wentBack.failed })}
            </p>
          )}
        </>
      )}
      <label className="flex items-center gap-2 text-sm font-medium">
        <input
          type="checkbox"
          checked={checks}
          onChange={(event) => setChecks(event.target.checked)}
          className="size-4 accent-primary"
        />
        {t("advanced.checks")}
      </label>
      {checks && (
        <div className="flex flex-col items-start gap-2" aria-live="polite">
          {checked?.state === "checking" && (
            <p role="status" className="text-sm text-muted-foreground">
              {t("advanced.checking")}
            </p>
          )}
          {checked?.state === "failed" && (
            <p role="alert" className="text-xs text-danger">
              {t("advanced.checkFailed", { reason: checked.reason })}
            </p>
          )}
          {found && !found.current && (
            <p role="status" className="text-sm text-muted-foreground">
              {t("advanced.devBuild")}
            </p>
          )}
          {found?.current && !found.available && (
            <p role="status" className="text-sm text-muted-foreground">
              {t("advanced.newest", { version: found.current })}
            </p>
          )}
          {found?.available && (
            <>
              <p role="status" className="text-sm font-medium">
                {t("advanced.available", {
                  latest: found.latest,
                  current: found.current,
                })}
              </p>
              <Brought />
              {fromPackage && !found.viaSystem && (
                <Button onClick={() => core.openLink(found.downloadUrl)}>
                  {t("advanced.download")}
                </Button>
              )}
              {fromPackage && (
                <p className="max-w-prose text-xs text-muted-foreground">
                  {t(found.viaSystem ? "update.system" : "update.verify")}
                </p>
              )}
            </>
          )}
          <Button
            variant="outline"
            disabled={checked?.state === "checking"}
            onClick={() => checkNow()}
          >
            {t("advanced.checkNow")}
          </Button>
        </div>
      )}
      <DaemonSection core={core} />
      <LeftFolders core={core} />
    </section>
  );
}

// The version the app brought by itself, or why it brought none.
function Brought() {
  const t = useT();
  const format = useFormat();
  const ready = useReady();
  const { checked, prepared, turnOn, turnOnFailed } = useUpdates();
  if (!prepared || checked?.state !== "found") return null;
  if (prepared.state === "preparing")
    return (
      <p className="text-sm text-muted-foreground">{t("update.preparing")}</p>
    );
  if (prepared.state === "failed")
    return (
      <p role="alert" className="text-xs text-danger">
        {t("update.failed", { reason: prepared.reason })}
      </p>
    );
  const { update } = prepared;
  const reason = packageWhy(update);
  if (reason) return <p className="max-w-prose text-sm">{t(reason)}</p>;
  if (!update.version)
    return (
      <p className="text-sm text-muted-foreground">{t("update.undone")}</p>
    );
  return (
    <>
      <p className="max-w-prose text-sm">
        {t("update.ready", { version: update.version })} {ready(update)}
      </p>
      <p className="text-xs text-muted-foreground">
        {t("update.currentSigned", {
          version: checked.update.current,
          date: format.date(checked.update.currentDate, {
            dateStyle: "medium",
          }),
        })}
      </p>
      {!update.turnedOn && (
        <Button onClick={turnOn}>{t("update.turnOn")}</Button>
      )}
      {turnOnFailed && (
        <p role="alert" className="text-xs text-danger">
          {t("update.failed", { reason: turnOnFailed })}
        </p>
      )}
    </>
  );
}

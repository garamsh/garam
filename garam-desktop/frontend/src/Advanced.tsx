import { Button } from "@garam/design/ui/button";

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
  return (
    <section className="flex flex-col gap-4 pt-2">
      <h2 className="text-lg font-semibold">{t("advanced.updates")}</h2>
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
              {!found.viaSystem && (
                <Button onClick={() => core.openLink(found.downloadUrl)}>
                  {t("advanced.download")}
                </Button>
              )}
              <p className="max-w-prose text-xs text-muted-foreground">
                {t(found.viaSystem ? "update.system" : "update.verify")}
              </p>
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

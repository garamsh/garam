import { Button } from "@garam/design/ui/button";
import { useState } from "react";

import type { HubCore } from "./hub";
import type { Core } from "./place";
import { useChecksForUpdates, useUpdateCheck } from "./updates";

// What a downloaded package is checked against: the fingerprint garam.sh
// publishes beside the download, not one this app holds.
export const VERIFY_HELP =
  "Before installing, check the package against the key fingerprint shown on the download page: run gpg --show-keys on its signing-key.asc and compare the fingerprint, then gpg --verify on the package’s signature.";

// Settings › This PC › Advanced: whether the app looks for a newer
// release, and what it found.
export function Advanced({
  core,
}: {
  core: Pick<Core, "openLink"> & Pick<HubCore, "checkUpdate">;
}) {
  const [checks, setChecks] = useChecksForUpdates();
  const [again, setAgain] = useState(0);
  const checked = useUpdateCheck(core, checks, again);
  const found = checked?.state === "found" ? checked.update : undefined;
  return (
    <section className="flex flex-col gap-4 pt-2">
      <h1 className="text-2xl font-bold tracking-tight">Advanced</h1>
      <label className="flex items-center gap-2 text-sm font-medium">
        <input
          type="checkbox"
          checked={checks}
          onChange={(event) => setChecks(() => event.target.checked)}
          className="size-4 accent-primary"
        />
        Check garam.sh for a new version
      </label>
      {checks && (
        <div className="flex flex-col items-start gap-2" aria-live="polite">
          {checked?.state === "checking" && (
            <p role="status" className="text-sm text-muted-foreground">
              Checking…
            </p>
          )}
          {checked?.state === "failed" && (
            <p role="alert" className="text-xs text-danger">
              Couldn’t check for a new version: {checked.reason}
            </p>
          )}
          {found && !found.current && (
            <p role="status" className="text-sm text-muted-foreground">
              This is a development build, so it asks garam.sh nothing.
            </p>
          )}
          {found?.current && !found.available && (
            <p role="status" className="text-sm text-muted-foreground">
              garam {found.current} is the newest version.
            </p>
          )}
          {found?.available && (
            <>
              <p role="status" className="text-sm font-medium">
                garam {found.latest} is available. You have {found.current}.
              </p>
              <Button onClick={() => core.openLink(found.downloadUrl)}>
                Download from garam.sh
              </Button>
              <p className="max-w-prose text-xs text-muted-foreground">
                {VERIFY_HELP}
              </p>
            </>
          )}
          <Button
            variant="outline"
            disabled={checked?.state === "checking"}
            onClick={() => setAgain((n) => n + 1)}
          >
            Check now
          </Button>
        </div>
      )}
    </section>
  );
}

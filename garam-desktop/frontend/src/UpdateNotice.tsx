import { Button } from "@garam/design/ui/button";
import { useState } from "react";

import { VERIFY_HELP } from "./Advanced";
import type { HubCore } from "./hub";
import type { Core } from "./place";
import { useChecksForUpdates, useUpdateCheck } from "./updates";

// A bar that tells the person a newer version is out, once the check
// finds one. It says nothing when the check is off, fails or finds
// none; Settings › This PC › Advanced is where those are read.
export function UpdateNotice({
  core,
}: {
  core: Pick<Core, "openLink"> & Pick<HubCore, "checkUpdate">;
}) {
  const [checks] = useChecksForUpdates();
  const checked = useUpdateCheck(core, checks);
  const [dismissed, setDismissed] = useState<string>();
  if (checked?.state !== "found" || !checked.update.available) return null;
  const { latest, downloadUrl } = checked.update;
  if (dismissed === latest) return null;
  return (
    <div
      role="status"
      className="flex flex-wrap items-center gap-3 rounded-md border bg-accent px-4 py-2 text-sm"
    >
      <span className="font-medium">garam {latest} is available.</span>
      <span className="text-xs text-muted-foreground">{VERIFY_HELP}</span>
      <span className="ml-auto flex gap-2">
        <Button size="sm" onClick={() => core.openLink(downloadUrl)}>
          Download
        </Button>
        <Button size="sm" variant="ghost" onClick={() => setDismissed(latest)}>
          Later
        </Button>
      </span>
    </div>
  );
}

import { Button } from "@garam/design/ui/button";
import { useState } from "react";

import { useT } from "./i18n";
import type { Core } from "./place";
import { useUpdates } from "./updates";

// A bar that tells the person a newer version is out, once the check
// finds one. It says nothing when the check is off, fails or finds
// none; Settings › This PC › Advanced is where those are read.
export function UpdateNotice({ core }: { core: Pick<Core, "openLink"> }) {
  const t = useT();
  const { checked } = useUpdates();
  const [dismissed, setDismissed] = useState<string>();
  if (checked?.state !== "found" || !checked.update.available) return null;
  const { latest, downloadUrl, viaSystem } = checked.update;
  if (dismissed === latest) return null;
  return (
    <div
      role="status"
      className="flex flex-wrap items-center gap-3 rounded-md border bg-accent px-4 py-2 text-sm"
    >
      <span className="font-medium">{t("update.available", { latest })}</span>
      <span className="text-xs text-muted-foreground">
        {t(viaSystem ? "update.system" : "update.verify")}
      </span>
      <span className="ml-auto flex gap-2">
        {!viaSystem && (
          <Button size="sm" onClick={() => core.openLink(downloadUrl)}>
            {t("update.download")}
          </Button>
        )}
        <Button size="sm" variant="ghost" onClick={() => setDismissed(latest)}>
          {t("update.later")}
        </Button>
      </span>
    </div>
  );
}

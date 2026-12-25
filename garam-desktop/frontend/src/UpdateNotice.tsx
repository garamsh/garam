import { Toast } from "@garam/design/ui/toast";
import { useState } from "react";

import { useT } from "./i18n";
import type { Core } from "./place";
import { useUpdates } from "./updates";

// Tells the person a newer version is out, once the check finds one. It
// says nothing when the check is off, fails or finds none; Settings ›
// This PC › Advanced is where those are read.
export function UpdateNotice({ core }: { core: Pick<Core, "openLink"> }) {
  const t = useT();
  const { checked } = useUpdates();
  const [dismissed, setDismissed] = useState<string>();
  if (checked?.state !== "found" || !checked.update.available) return null;
  const { latest, downloadUrl, viaSystem } = checked.update;
  if (dismissed === latest) return null;
  return (
    <Toast
      card
      title={t("update.available", { latest })}
      text={t(viaSystem ? "update.system" : "update.cuts")}
      action={
        viaSystem
          ? undefined
          : {
              label: t("update.download"),
              run: () => void core.openLink(downloadUrl),
            }
      }
      close={() => setDismissed(latest)}
    />
  );
}

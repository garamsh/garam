import { Button } from "@garam/design/ui/button";
import { useState } from "react";

import { useT } from "../i18n";
import { message } from "../lib/message";
import { usePlatform } from "../lib/platform";
import type { Core } from "../core/place";

// Says the keyring is locked and has the person unlock it. done runs
// after each attempt, so what was held back is read again.
export function KeyringNotice({
  core,
  done,
}: {
  core: Core;
  done: () => void;
}) {
  const t = useT();
  const [busy, setBusy] = useState(false);
  const [failure, setFailure] = useState<string>();
  const { os } = usePlatform();
  const unlock = () => {
    setBusy(true);
    setFailure(undefined);
    core
      .unlockKeyring()
      .catch((error: unknown) => setFailure(message(error, t)))
      .finally(() => {
        setBusy(false);
        done();
      });
  };
  // Windows locks no keyring against its owner, so there is none to open.
  if (os === "windows") return null;
  return (
    <div className="flex flex-col items-start gap-2 px-2">
      <p className="text-sm text-muted-foreground">
        {t("error.secret.keyring_locked")}
      </p>
      <Button variant="outline" size="sm" disabled={busy} onClick={unlock}>
        {t("cowork.unlock")}
      </Button>
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {failure}
        </p>
      )}
    </div>
  );
}

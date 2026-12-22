import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogTitle,
} from "@garam/design/ui/alert-dialog";
import { Button } from "@garam/design/ui/button";
import { useEffect, useState } from "react";

import { keepCowork } from "./Cowork";
import { useT } from "./i18n";
import type { Core } from "./place";

// Closing the app writes what Cowork still holds, and asks only where
// that cannot be kept.
export function CloseGuard({ core }: { core: Core }) {
  const t = useT();
  const [asking, setAsking] = useState(false);
  useEffect(
    () =>
      core.onClosing(() => {
        void core.closingHeard();
        void keepCowork(core).then((all) =>
          all ? core.close() : setAsking(true),
        );
      }),
    [core],
  );
  const stay = () => {
    setAsking(false);
    void core.closingStay();
  };
  return (
    <AlertDialog open={asking} onOpenChange={(open) => !open && stay()}>
      <AlertDialogContent>
        <AlertDialogTitle>{t("shell.unsaved.title")}</AlertDialogTitle>
        <AlertDialogDescription>
          {t("shell.unsaved.about")}
        </AlertDialogDescription>
        <div className="flex justify-end gap-2">
          <AlertDialogCancel>{t("shell.unsaved.stay")}</AlertDialogCancel>
          <Button variant="destructive" onClick={() => void core.close()}>
            {t("shell.unsaved.close")}
          </Button>
        </div>
      </AlertDialogContent>
    </AlertDialog>
  );
}

import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogTitle,
} from "@garam/design/ui/alert-dialog";
import { Button } from "@garam/design/ui/button";
import { useState } from "react";

import { useT } from "../i18n";
import { message } from "../lib/message";

/** A button that deletes email for good, once that is confirmed. */
export function EmailDelete({
  title,
  note,
  run,
}: {
  title: string;
  note: string;
  run: () => Promise<void>;
}) {
  const t = useT();
  const [asking, setAsking] = useState(false);
  const [busy, setBusy] = useState(false);
  const [failure, setFailure] = useState<string>();
  const press = () => {
    setBusy(true);
    setFailure(undefined);
    run()
      .then(
        () => setAsking(false),
        (error: unknown) =>
          setFailure(t("email.deleteFailed", { reason: message(error, t) })),
      )
      .finally(() => setBusy(false));
  };
  return (
    <>
      <Button
        size="sm"
        variant="outline"
        className="touch:h-11"
        onClick={() => setAsking(true)}
      >
        {t("email.delete")}
      </Button>
      <AlertDialog
        open={asking}
        onOpenChange={(open) => !open && !busy && setAsking(false)}
      >
        <AlertDialogContent className="gap-3 p-6">
          <AlertDialogTitle>{title}</AlertDialogTitle>
          <AlertDialogDescription>{note}</AlertDialogDescription>
          {failure && (
            <p role="alert" className="text-sm text-destructive">
              {failure}
            </p>
          )}
          <div className="flex justify-end gap-2">
            <AlertDialogCancel disabled={busy}>
              {t("email.cancel")}
            </AlertDialogCancel>
            <Button variant="destructive" disabled={busy} onClick={press}>
              {t("email.delete")}
            </Button>
          </div>
        </AlertDialogContent>
      </AlertDialog>
    </>
  );
}

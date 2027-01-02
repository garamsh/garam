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
import type { Word } from "../messages.en";

/**
 * Asks once more before what cannot be taken back. It stays until that
 * is done, and says why it was not.
 */
export function EmailConfirm({
  title,
  note,
  act,
  destroys = false,
  run,
  why,
  close,
}: {
  title: string;
  note: string;
  act: Word;
  destroys?: boolean;
  run: () => Promise<void>;
  why: (error: unknown) => string;
  close: () => void;
}) {
  const t = useT();
  const [busy, setBusy] = useState(false);
  const [failure, setFailure] = useState<string>();
  const press = () => {
    setBusy(true);
    setFailure(undefined);
    run()
      .then(close, (error: unknown) => setFailure(why(error)))
      .finally(() => setBusy(false));
  };
  return (
    <AlertDialog open onOpenChange={(open) => !open && !busy && close()}>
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
          <Button
            variant={destroys ? "destructive" : "default"}
            disabled={busy}
            onClick={press}
          >
            {t(act)}
          </Button>
        </div>
      </AlertDialogContent>
    </AlertDialog>
  );
}

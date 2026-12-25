import { type FormEvent, type ReactNode, useState } from "react";

import { Button } from "../ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogTitle,
} from "../ui/dialog";
import { useEnv } from "./env";

// The look of a select, as the other forms draw it.
export const SELECT =
  "h-9 rounded-md border bg-background px-2 text-sm font-normal";

// The window every step of a seat is taken in. The platform decides who
// may; its refusal is said here and the window stays.
export function SeatDialog({
  title,
  action,
  destroys,
  complete,
  run,
  close,
  children,
}: {
  title: string;
  action: string;
  destroys?: boolean;
  // Whether what the step needs is there.
  complete: boolean;
  run: () => Promise<unknown>;
  // The step was taken, or given up.
  close: (done: boolean) => void;
  children: ReactNode;
}) {
  const { t, why } = useEnv();
  const [busy, setBusy] = useState(false);
  const [failure, setFailure] = useState<string>();
  const submit = (event: FormEvent) => {
    event.preventDefault();
    if (!complete || busy) return;
    setBusy(true);
    setFailure(undefined);
    run().then(
      () => close(true),
      (error: unknown) => {
        setFailure(why(error));
        setBusy(false);
      },
    );
  };
  return (
    <Dialog open onOpenChange={(open) => !open && close(false)}>
      <DialogContent className="max-h-[calc(100dvh-2rem)] gap-4 overflow-y-auto p-6 sm:max-w-lg">
        <DialogTitle className="text-xl font-bold break-words">
          {title}
        </DialogTitle>
        <DialogDescription className="sr-only">{title}</DialogDescription>
        <form onSubmit={submit} className="flex min-w-0 flex-col gap-4">
          {children}
          {failure && (
            <p role="alert" className="text-xs text-danger">
              {t("seat.failed", { reason: failure })}
            </p>
          )}
          <div className="flex justify-end gap-2">
            <Button
              type="button"
              variant="outline"
              onClick={() => close(false)}
            >
              {t("seat.cancel")}
            </Button>
            <Button
              type="submit"
              variant={destroys ? "destructive" : "default"}
              disabled={!complete || busy}
            >
              {action}
            </Button>
          </div>
        </form>
      </DialogContent>
    </Dialog>
  );
}

export function Field({
  label,
  children,
}: {
  label: string;
  children: ReactNode;
}) {
  return (
    <label className="flex flex-col gap-1.5 text-sm font-medium">
      {label}
      {children}
    </label>
  );
}

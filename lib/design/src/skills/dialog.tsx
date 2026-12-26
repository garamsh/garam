import {
  type FormEvent,
  type ReactNode,
  useEffect,
  useRef,
  useState,
} from "react";

import { INK } from "../seats/dialog";
import { Button } from "../ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogTitle,
} from "../ui/dialog";
import { useEnv } from "./env";

// The window a step of a skill is taken in. Its refusal is said here
// and the window stays.
export function SkillDialog({
  title,
  action,
  destroys,
  complete,
  run,
  refused,
  close,
  late,
  children,
}: {
  title: string;
  action: string;
  destroys?: boolean;
  // Whether what the step needs is there.
  complete: boolean;
  run: () => Promise<unknown>;
  // Words for a failure the window handles itself.
  refused?: (error: unknown) => string | undefined;
  close: (done: boolean) => void;
  // The step was taken after the window was left, which moves nobody.
  late?: () => void;
  children: ReactNode;
}) {
  const { t, why } = useEnv();
  const [busy, setBusy] = useState(false);
  const [failure, setFailure] = useState<string>();
  const shown = useRef(true);
  useEffect(() => {
    shown.current = true;
    return () => {
      shown.current = false;
    };
  }, []);
  const submit = (event: FormEvent) => {
    event.preventDefault();
    if (busy || !complete) return;
    setBusy(true);
    setFailure(undefined);
    run().then(
      () => (shown.current ? close(true) : late?.()),
      (error: unknown) => {
        setFailure(
          refused?.(error) ?? t("skills.failed", { reason: why(error) }),
        );
        setBusy(false);
      },
    );
  };
  return (
    <Dialog open onOpenChange={(open) => !open && close(false)}>
      <DialogContent className="max-h-[calc(100dvh-2rem)] gap-4 overflow-y-auto p-6 sm:max-w-2xl">
        <DialogTitle className="text-xl font-bold break-words break-keep">
          {title}
        </DialogTitle>
        <DialogDescription className="sr-only">{title}</DialogDescription>
        <form onSubmit={submit} className="flex min-w-0 flex-col gap-4">
          {children}
          {failure && (
            <p role="alert" className="text-xs text-danger">
              {failure}
            </p>
          )}
          <div className="flex justify-end gap-2">
            <Button
              type="button"
              variant="outline"
              onClick={() => close(false)}
            >
              {t("skills.cancel")}
            </Button>
            <Button
              type="submit"
              variant={destroys ? "destructive" : "default"}
              className={destroys ? undefined : INK}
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

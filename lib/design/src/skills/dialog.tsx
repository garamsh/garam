import {
  type FormEvent,
  type ReactNode,
  useEffect,
  useRef,
  useState,
} from "react";

import { cn } from "../lib/class-names";
import { INK } from "../seats/dialog";
import { Button } from "../ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogTitle,
} from "../ui/dialog";
import { useEnv } from "./env";

const NARROW =
  "h-9 rounded-row px-4 font-[550] max-md:h-12 max-md:flex-1 max-md:text-base";
// A sheet from the bottom on a narrow screen.
const SHEET =
  "pb-5 sm:max-w-120 max-md:top-auto max-md:bottom-0 max-md:left-0 max-md:max-w-full max-md:translate-x-0 max-md:translate-y-0 max-md:px-4 max-md:pt-5 max-md:pb-6";

// The window a step of a skill is taken in. Its refusal is said here
// and the window stays.
export function SkillDialog({
  title,
  action,
  destroys,
  narrow,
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
  // The library's window: a short form, with taller buttons.
  narrow?: boolean;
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
      <DialogContent
        className={cn(
          "max-h-[calc(100dvh-2rem)] gap-4 overflow-y-auto p-6 sm:max-w-2xl",
          narrow && SHEET,
        )}
      >
        <DialogTitle
          className={cn(
            "text-xl font-bold break-words break-keep",
            narrow && "pr-8 text-lg font-[650]",
          )}
        >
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
              className={narrow ? NARROW : undefined}
              onClick={() => close(false)}
            >
              {t("skills.cancel")}
            </Button>
            <Button
              type="submit"
              variant={destroys ? "destructive" : "default"}
              className={cn(!destroys && INK, narrow && NARROW)}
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

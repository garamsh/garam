import {
  type FormEvent,
  type ReactNode,
  useEffect,
  useRef,
  useState,
} from "react";

import { Button } from "../ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogTitle,
} from "../ui/dialog";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "../ui/select";
import { useEnv } from "./env";

// The button that takes a step is ink, as the Teams screen's is: the
// desktop's primary is its blue.
export const INK = "bg-foreground text-background hover:bg-foreground/85";

// The window every step of a seat is taken in. The platform decides who
// may; its refusal is said here and the window stays.
export function SeatDialog({
  title,
  action,
  destroys,
  complete,
  run,
  unsure,
  refuse,
  close,
  children,
}: {
  title: string;
  action: string;
  destroys?: boolean;
  // Whether what the step needs is there.
  complete: boolean;
  run: () => Promise<unknown>;
  // Where a failure leaves it unknown whether the step was taken, the
  // way to find out.
  unsure?: (error: unknown) => (() => Promise<boolean>) | undefined;
  // The other answer, where the window asks for one: it stands where
  // giving up would, which the window's X does.
  refuse?: () => Promise<unknown>;
  // The step was taken, or given up.
  close: (done: boolean) => void;
  children: ReactNode;
}) {
  const { t, why } = useEnv();
  const [busy, setBusy] = useState(false);
  const [failure, setFailure] = useState<string>();
  // Set while that could not be found out: the step is not sent again
  // before it is.
  const [unknown, setUnknown] = useState<() => Promise<boolean>>();
  const gone = useRef(false);
  useEffect(() => {
    gone.current = false;
    return () => {
      gone.current = true;
    };
  }, []);
  // A window closed on the way has the list read once more.
  const stay = (reason: string) => {
    if (gone.current) close(false);
    else {
      setFailure(reason);
      setBusy(false);
    }
  };
  const find = (taken: () => Promise<boolean>, reason: string) =>
    taken().then(
      (done) => {
        if (done) close(true);
        else {
          setUnknown(undefined);
          stay(reason);
        }
      },
      () => {
        setUnknown(() => taken);
        stay(reason);
      },
    );
  const take = (answer: () => Promise<unknown>) => {
    setBusy(true);
    setFailure(undefined);
    answer().then(
      () => close(true),
      (error: unknown) => {
        const taken = unsure?.(error);
        if (taken && !gone.current) void find(taken, why(error));
        else stay(why(error));
      },
    );
  };
  const submit = (event: FormEvent) => {
    event.preventDefault();
    if (busy) return;
    if (unknown) {
      setBusy(true);
      find(unknown, failure ?? "");
    } else if (complete) take(run);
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
            {refuse ? (
              <Button
                type="button"
                variant="outline"
                disabled={busy}
                onClick={() => take(refuse)}
              >
                {t("seat.decline")}
              </Button>
            ) : (
              <Button
                type="button"
                variant="outline"
                onClick={() => close(false)}
              >
                {t("seat.cancel")}
              </Button>
            )}
            <Button
              type="submit"
              variant={destroys ? "destructive" : "default"}
              className={destroys ? undefined : INK}
              disabled={(!unknown && !complete) || busy}
            >
              {unknown ? t("seat.check") : action}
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

// The radix select takes no empty value, which `none` stands for.
const NONE = "-";

export function Pick({
  label,
  value,
  choose,
  none,
  placeholder,
  options,
}: {
  label: string;
  value: string;
  choose: (value: string) => void;
  // The words of the empty choice, where there is one.
  none?: string;
  placeholder?: string;
  options: { id: string; name: string }[];
}) {
  return (
    <Select
      value={value || (none === undefined ? "" : NONE)}
      onValueChange={(next) => choose(next === NONE ? "" : next)}
    >
      <SelectTrigger aria-label={label} className="w-full font-normal">
        <SelectValue placeholder={placeholder} />
      </SelectTrigger>
      <SelectContent position="popper">
        {none !== undefined && <SelectItem value={NONE}>{none}</SelectItem>}
        {options.map((one) => (
          <SelectItem key={one.id} value={one.id}>
            {one.name}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  );
}

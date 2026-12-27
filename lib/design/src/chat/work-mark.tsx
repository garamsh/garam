import { CheckIcon, ClockIcon, SquareIcon, XIcon } from "lucide-react";

import { StatusMark } from "../components/status-mark";
import { cn } from "../lib/class-names";
import type { StepState, WorkState } from "./work";
import type { Say, Word } from "./words";

const WORDS: Record<StepState | WorkState, Word> = {
  running: "work.running",
  waiting: "work.waiting",
  done: "work.done",
  failed: "work.failed",
  stopped: "work.stopped",
  cancelled: "work.cancelled",
};

// How a work or a step stands, as a mark that says it in words too.
export function WorkMark({
  state,
  say,
  className,
}: {
  state: StepState | WorkState;
  say: Say;
  className?: string;
}) {
  const label = say(WORDS[state]);
  const box = cn("flex size-4 shrink-0 items-center justify-center", className);
  if (state === "running")
    return (
      <span className={box}>
        <StatusMark kind="bot" status="working" label={label} />
      </span>
    );
  const Icon = {
    waiting: ClockIcon,
    done: CheckIcon,
    failed: XIcon,
    stopped: SquareIcon,
    cancelled: SquareIcon,
  }[state];
  return (
    <span role="img" aria-label={label} className={box}>
      <Icon
        aria-hidden
        className={cn(
          "size-3.5 text-muted-foreground",
          state === "failed" && "text-destructive",
          Icon === SquareIcon && "size-3",
        )}
      />
    </span>
  );
}

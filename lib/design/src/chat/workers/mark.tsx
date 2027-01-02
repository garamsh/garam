import {
  CheckIcon,
  CircleAlertIcon,
  ClockIcon,
  MessageCircleIcon,
  SquareIcon,
  Undo2Icon,
} from "lucide-react";

import { StatusMark } from "../../components/status-mark";
import { cn } from "../../lib/class-names";
import type { WorkerState } from "./model";

const ICONS = {
  waiting: ClockIcon,
  asking: MessageCircleIcon,
  done: CheckIcon,
  failed: CircleAlertIcon,
  stopped: SquareIcon,
  dismissed: Undo2Icon,
};

// How a worker stands, as a mark that says it in words too. Every state
// takes the same box, so that the words beside them begin in one line.
export function WorkerMark({
  state,
  label,
}: {
  state: WorkerState;
  label: string;
}) {
  const box = "flex size-4 shrink-0 items-center justify-center";
  if (state === "working")
    return (
      <span className={box}>
        <StatusMark kind="bot" status="working" label={label} />
      </span>
    );
  const Icon = ICONS[state];
  return (
    <span role="img" aria-label={label} className={box}>
      <Icon
        aria-hidden
        className={cn(
          "size-4 text-muted-foreground",
          state === "failed" && "text-destructive",
          state === "stopped" && "size-3",
        )}
      />
    </span>
  );
}

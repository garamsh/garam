import { CheckIcon } from "lucide-react";
import { useState } from "react";

import { Face } from "../arrivals/face";
import { cn } from "../lib/class-names";
import { useEnv } from "../task-pages/env";
import type { PageLine } from "./port";

/**
 * A task as a line of the page it was made in: whether it is done, its
 * title, who has it and how it stands. Where the reader is not in the
 * task it opens nothing, and pressing it says why.
 */
export function CheckLine({
  task,
  openTask,
}: {
  task: PageLine;
  // Absent where the reader is not in the task.
  openTask?: (task: string) => void;
}) {
  const { t } = useEnv();
  const [why, setWhy] = useState(false);
  const done = task.stage === "done";
  const holders = [task.assignee, ...(task.helpers ?? [])];
  return (
    <>
      <button
        type="button"
        data-share-at={openTask ? task.id : undefined}
        data-task-line
        aria-expanded={openTask ? undefined : why}
        className="-mx-3 flex min-h-11 w-[calc(100%+1.5rem)] items-center gap-3 rounded-row px-3 text-left text-base outline-none hover:bg-muted focus-visible:ring-3 focus-visible:ring-ring/50 data-asked:bg-muted"
        onClick={() => (openTask ? openTask(task.id) : setWhy((on) => !on))}
      >
        <span
          aria-hidden
          className={cn(
            "grid size-5 shrink-0 place-items-center rounded-md",
            done ? "bg-ok text-background" : "border border-input",
          )}
        >
          {done && <CheckIcon className="size-4" />}
        </span>
        <span
          className={cn(
            "min-w-0 flex-1 truncate",
            done && "text-muted-foreground",
          )}
        >
          {task.title || t("taskPages.untitled")}
        </span>
        <span className="flex shrink-0 -space-x-1.5">
          {holders.map((one) => (
            <span key={one.id} className="rounded-full ring-2 ring-background">
              <Face sender={one} size={24} />
            </span>
          ))}
        </span>
        <span className="sr-only">
          {holders.map((one) => one.name).join(", ")}
        </span>
        <span
          className={cn(
            "w-18 shrink-0 truncate text-right text-sm",
            task.stage === "yours"
              ? "font-semibold text-brand"
              : "text-muted-foreground",
          )}
        >
          {t(`taskPages.stage.${task.stage}`)}
        </span>
      </button>
      {why && (
        <p role="status" className="pl-8 text-sm text-muted-foreground">
          {t("taskPages.line.only")}
        </p>
      )}
    </>
  );
}

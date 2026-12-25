import { ChevronDownIcon, ChevronRightIcon } from "lucide-react";
import { useState } from "react";

import { cn } from "../lib/utils";
import { Button } from "../ui/button";
import { duration, lasted, useNow, type Work } from "./work";
import { WorkMark } from "./work-mark";
import type { Say } from "./words";

/**
 * The number beside a bot's work in a list, which opens that many rows.
 */
export function WorkCount({
  count,
  open,
  toggle,
  label,
  controls,
  className,
}: {
  count: number;
  open: boolean;
  toggle: () => void;
  // Says what a press does and, while folded, the number.
  label: string;
  // The ids of the rows it opens.
  controls?: string;
  className?: string;
}) {
  if (count === 0) return null;
  const Icon = open ? ChevronDownIcon : ChevronRightIcon;
  return (
    <button
      type="button"
      aria-expanded={open}
      aria-controls={open ? controls : undefined}
      aria-label={label}
      title={label}
      onClick={toggle}
      className={cn(
        "inline-flex shrink-0 items-center gap-0.5 rounded-action px-1 text-xs text-muted-foreground tabular-nums outline-none hover:text-foreground focus-visible:ring-3 focus-visible:ring-ring/50 max-md:min-h-11 max-md:min-w-11 max-md:justify-center max-md:text-sm",
        className,
      )}
    >
      {count}
      <Icon aria-hidden className="size-3.5" />
    </button>
  );
}

const ROW =
  "flex w-full min-w-0 items-center gap-2.25 rounded-row px-2 text-left text-xs max-md:min-h-11 max-md:text-read";

const ended = (work: Work) =>
  work.state !== "running" && work.state !== "waiting";

// How a work stands and its name.
export function WorkName({ work, say }: { work: Work; say: Say }) {
  return (
    <>
      <WorkMark state={work.state} say={say} />
      <span
        className={cn(
          "min-w-0 flex-1 truncate",
          ended(work) && "text-muted-foreground",
        )}
      >
        {work.name ||
          say(work.state === "waiting" ? "work.waiting" : "work.working")}
      </span>
    </>
  );
}

// How long a work has run, or when it ended as `at` says it; one that
// waits has neither.
export function WorkTime({
  work,
  now,
  say,
  at,
}: {
  work: Work;
  now: number;
  say: Say;
  at: (ended: string) => string;
}) {
  if (work.state === "waiting" && !work.stopping) return null;
  if (work.stopping)
    return (
      <span className="shrink-0 text-stamp text-muted-foreground">
        {say("work.stopping")}
      </span>
    );
  return (
    <span className="shrink-0 text-stamp text-muted-foreground tabular-nums">
      {work.endedAt ? at(work.endedAt) : duration(lasted(work, now), say)}
    </span>
  );
}

/**
 * A bot's works as the rows under its chat in a list: how each stands,
 * its name, and how long it has run or when it ended.
 */
export function WorkRows({
  works,
  say,
  time,
  open,
}: {
  works: readonly Work[];
  say: Say;
  // A time as the screen says one.
  time: (at: string) => string;
  open?: (id: string) => void;
}) {
  const now = useNow(works.some((work) => work.state === "running"));
  return (
    <ul aria-label={say("work.record")} className="flex flex-col">
      {works.map((work) => {
        const row = cn(ROW, "min-h-7.5");
        const inside = (
          <>
            <WorkName work={work} say={say} />
            <WorkTime work={work} now={now} say={say} at={time} />
          </>
        );
        return (
          <li key={work.id}>
            {open ? (
              <button
                type="button"
                onClick={() => open(work.id)}
                className={cn(
                  row,
                  "outline-none hover:bg-muted focus-visible:ring-3 focus-visible:ring-ring/50",
                )}
              >
                {inside}
              </button>
            ) : (
              <div className={row}>{inside}</div>
            )}
          </li>
        );
      })}
    </ul>
  );
}

// How many works a record draws before the rest are asked for.
const RECORD_SHOWN = 50;

/**
 * The works of a chat in its panel, the newest first.
 */
export function WorkRecord({
  works,
  say,
  open,
}: {
  works: readonly Work[];
  say: Say;
  open: (id: string) => void;
}) {
  // One that waits counts too: its time is how long it has waited.
  const now = useNow(works.some((work) => !ended(work)));
  const [all, setAll] = useState(false);
  if (works.length === 0) return null;
  const shown = all ? works : works.slice(0, RECORD_SHOWN);
  return (
    <section aria-label={say("work.record")} className="flex flex-col">
      <h3 className="mx-2 mb-1.5 text-xs font-medium text-muted-foreground">
        {say("work.record")}
      </h3>
      <ul className="flex flex-col">
        {shown.map((work) => (
          <li key={work.id}>
            <button
              type="button"
              onClick={() => open(work.id)}
              className="flex min-h-10 w-full min-w-0 items-center gap-2.75 rounded-row px-2 text-left text-sm outline-none hover:bg-muted focus-visible:ring-3 focus-visible:ring-ring/50 max-md:min-h-12"
            >
              <WorkMark state={work.state} say={say} />
              <span className="min-w-0 flex-1 truncate">
                {work.name || say("work.working")}
              </span>
              <span className="shrink-0 text-stamp text-muted-foreground tabular-nums">
                {work.stopping
                  ? say("work.stopping")
                  : duration(lasted(work, now), say)}
              </span>
            </button>
          </li>
        ))}
      </ul>
      {shown.length < works.length && (
        <Button
          type="button"
          variant="ghost"
          size="sm"
          className="self-start text-muted-foreground"
          onClick={() => setAll(true)}
        >
          {say("work.more")}
        </Button>
      )}
    </section>
  );
}

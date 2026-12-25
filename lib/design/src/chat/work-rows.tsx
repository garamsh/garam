import { ChevronDownIcon, ChevronRightIcon } from "lucide-react";

import { cn } from "../lib/utils";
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
  className,
}: {
  count: number;
  open: boolean;
  toggle: () => void;
  label: string;
  className?: string;
}) {
  if (count === 0) return null;
  const Icon = open ? ChevronDownIcon : ChevronRightIcon;
  return (
    <button
      type="button"
      aria-expanded={open}
      aria-label={label}
      title={label}
      onClick={toggle}
      className={cn(
        "inline-flex shrink-0 items-center gap-0.5 rounded-action px-1 text-xs text-muted-foreground tabular-nums outline-none hover:text-foreground focus-visible:ring-3 focus-visible:ring-ring/50 max-md:min-h-11 max-md:min-w-11 max-md:justify-center",
        className,
      )}
    >
      {count}
      <Icon aria-hidden className="size-3.5" />
    </button>
  );
}

/**
 * A bot's works as rows: how each stands, its name, and how long it has
 * run or when it ended.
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
        const ended = work.state !== "running" && work.state !== "waiting";
        const row =
          "flex min-h-8 w-full min-w-0 items-center gap-2.25 rounded-row px-2 text-left text-xs max-md:min-h-11";
        const inside = (
          <>
            <WorkMark state={work.state} say={say} />
            <span
              className={cn(
                "min-w-0 flex-1 truncate",
                ended && "text-muted-foreground",
              )}
            >
              {work.name ||
                say(work.state === "waiting" ? "work.waiting" : "work.working")}
            </span>
            {work.state !== "waiting" && (
              <span className="shrink-0 text-stamp text-muted-foreground tabular-nums">
                {work.endedAt
                  ? say("work.endedAt", { time: time(work.endedAt) })
                  : duration(lasted(work, now), say)}
              </span>
            )}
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
  const now = useNow(works.some((work) => work.state === "running"));
  if (works.length === 0) return null;
  return (
    <section aria-label={say("work.record")} className="flex flex-col">
      <h3 className="mx-2 mb-1.5 text-xs font-medium text-muted-foreground">
        {say("work.record")}
      </h3>
      <ul className="flex flex-col">
        {works.map((work) => (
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
                {duration(lasted(work, now), say)}
              </span>
            </button>
          </li>
        ))}
      </ul>
    </section>
  );
}

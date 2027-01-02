import { ChevronDownIcon, ChevronRightIcon } from "lucide-react";
import { type ReactNode, useId, useState } from "react";

import { cn } from "../lib/class-names";
import {
  CARD_STEPS,
  duration,
  lasted,
  QUIET_AFTER,
  stepText,
  useNow,
  type Work,
  type WorkStep,
  workTitle,
} from "./work";
import { WorkMark } from "./work-mark";
import type { Say } from "./words";

const pressed =
  "outline-none hover:bg-muted focus-visible:ring-3 focus-visible:ring-ring/50";

/**
 * What the bot does now, at the foot of its chat: the work's name, how
 * long it has run, and its newest steps with one line for those before.
 */
export function WorkCard({
  work,
  steps,
  total = steps.length,
  asked,
  disconnected = false,
  say,
  open,
  chosen,
  all = false,
  after,
}: {
  work: Work;
  // In the order they started.
  steps: readonly WorkStep[];
  // Every step the work had, those no longer kept among them.
  total?: number;
  // The first line of the person's message, which names a work its bot
  // did not.
  asked?: string;
  // Whether the bot's place has stopped answering.
  disconnected?: boolean;
  say: Say;
  // Opens one step; absent, the steps are only listed.
  open?: (id: string) => void;
  chosen?: string;
  // Lists every step held, as the panel of one work does.
  all?: boolean;
  // A line under the steps, such as the one of the workers it started.
  after?: ReactNode;
}) {
  const [folded, setFolded] = useState(false);
  const now = useNow(work.state === "running" || work.state === "waiting");
  const list = useId();
  const shown = all ? steps : steps.slice(-CARD_STEPS);
  const earlier = total - shown.length;
  const quiet = work.newsAt ? now - Date.parse(work.newsAt) : 0;
  const news = disconnected
    ? say("work.disconnected")
    : work.state === "running" && quiet >= QUIET_AFTER
      ? say("work.quiet", { minutes: Math.floor(quiet / 60_000) })
      : undefined;
  // Read once as it appears: the minutes shown go on counting.
  const told = disconnected
    ? news
    : news && say("work.quiet", { minutes: QUIET_AFTER / 60_000 });
  return (
    <section
      aria-label={say("work.stepsOf")}
      className="w-full rounded-card border bg-card px-1.5 py-1"
    >
      <button
        type="button"
        aria-expanded={!folded}
        aria-controls={list}
        onClick={() => setFolded(!folded)}
        className={cn(
          // On a phone the press reaches above the row, where nothing else is.
          "relative flex h-9 w-full items-center gap-2 rounded-row pr-1.5 pl-2 text-left text-sm font-medium max-md:after:absolute max-md:after:inset-x-0 max-md:after:-top-1.5 max-md:after:bottom-0",
          pressed,
        )}
      >
        <WorkMark state={work.state} say={say} />
        <span className="min-w-0 flex-1 truncate">
          {work.name || asked || workTitle(work, say)}
          {work.stopping && (
            <span className="ml-2 font-normal text-muted-foreground">
              {say("work.stopping")}
            </span>
          )}
          {work.progress && (
            <span className="ml-2 font-normal text-muted-foreground">
              {say("work.progress", work.progress)}
            </span>
          )}
        </span>
        <span className="shrink-0 text-stamp font-normal text-muted-foreground tabular-nums">
          {duration(lasted(work, now), say)}
        </span>
        <ChevronDownIcon
          aria-hidden
          className={cn(
            "size-4 shrink-0 text-muted-foreground",
            folded && "-rotate-90",
          )}
        />
      </button>
      <span role="status" className="sr-only">
        {told}
      </span>
      {/* Heard from the status above. */}
      {news && (
        <p aria-hidden className="px-2 pb-1 text-xs text-muted-foreground">
          {news}
        </p>
      )}
      <ul id={list} hidden={folded} className="pb-0.5">
        {earlier > 0 && (
          <li className="px-2 py-1.5 text-xs text-muted-foreground">
            {say("work.earlier", { count: earlier })}
          </li>
        )}
        {shown.map((step) => (
          <li key={step.id}>
            <StepRow
              step={step}
              now={now}
              say={say}
              open={open}
              chosen={step.id === chosen}
            />
          </li>
        ))}
        {after && <li className="empty:hidden">{after}</li>}
      </ul>
    </section>
  );
}

function StepRow({
  step,
  now,
  say,
  open,
  chosen,
}: {
  step: WorkStep;
  now: number;
  say: Say;
  open?: (id: string) => void;
  chosen: boolean;
}) {
  const { title, target } = stepText(step, say);
  const row = cn(
    "flex min-h-8 w-full items-center gap-2 rounded-row px-2 text-left text-sm",
    step.parent && "pl-7",
    chosen && "bg-muted",
  );
  const inside = (
    <>
      <WorkMark state={step.state} say={say} />
      <span className="max-w-3/5 shrink-0 truncate font-medium">{title}</span>
      <span className="min-w-0 flex-1 truncate text-xs text-muted-foreground">
        {target}
      </span>
      {!!step.exitCode && (
        <span className="shrink-0 text-xs text-destructive">
          {say("work.exit", { code: step.exitCode })}
        </span>
      )}
      <span className="shrink-0 text-stamp text-muted-foreground tabular-nums">
        {duration(lasted(step, now), say)}
      </span>
    </>
  );
  if (!open) return <div className={row}>{inside}</div>;
  return (
    <button
      type="button"
      aria-current={chosen || undefined}
      onClick={() => open(step.id)}
      // Rows touch, so a taller press on a smaller row would take its
      // neighbour's.
      className={cn(row, pressed, "max-md:min-h-11")}
    >
      {inside}
    </button>
  );
}

/**
 * An ended work, as the line above its answer: how many steps and how
 * long, which opens them.
 */
export function WorkLine({
  work,
  total,
  say,
  open,
}: {
  work: Work;
  total: number;
  say: Say;
  open?: () => void;
}) {
  const inside = (
    <>
      <WorkMark state={work.state} say={say} />
      {work.state === "stopped" && <span>{say("work.stopped")}</span>}
      {total > 0 && (
        <span>
          {say(total === 1 ? "work.stepCountOne" : "work.stepCount", {
            count: total,
          })}
        </span>
      )}
      <span className="tabular-nums">
        {duration(lasted(work, Date.parse(work.startedAt)), say)}
      </span>
      {open && total > 0 && (
        <ChevronRightIcon aria-hidden className="size-3.5" />
      )}
    </>
  );
  const line = "mb-2 flex items-center gap-2 text-xs text-muted-foreground";
  if (!open || total === 0) return <div className={line}>{inside}</div>;
  return (
    <button
      type="button"
      onClick={open}
      className={cn(
        line,
        "rounded-row outline-none hover:text-foreground focus-visible:ring-3 focus-visible:ring-ring/50 max-md:min-h-11",
      )}
    >
      {inside}
    </button>
  );
}

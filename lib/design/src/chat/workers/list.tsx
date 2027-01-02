import { ChevronRightIcon, SquareIcon } from "lucide-react";
import { useState } from "react";

import { cn } from "../../lib/class-names";
import { Button } from "../../ui/button";
import { duration, useNow } from "../work";
import type { Say } from "../words";
import { Confirm } from "./confirm";
import { WorkerMark } from "./mark";
import { atWork, ENDED_SHOWN, type Worker, workedFor } from "./model";
import { named, type WorkerSay, whyLine } from "./words";

interface Words {
  // The lead bot's name.
  bot: string;
  say: Say;
  workerSay: WorkerSay;
  // A time of day as the screen says one.
  time: (at: string) => string;
  // A size in bytes as the screen says one.
  size: (bytes: number) => string;
}

// What a waiting row offers to do about what it waits for, where the app
// can do it.
interface Ways {
  signIn?: (id: string) => void;
  seeStopSwitch?: () => void;
}

/**
 * The workers of the open chat in its panel: those at work with a way to
 * stop each and all of them, then those whose work is over, the newest
 * five first. A group with nobody in it is not drawn.
 */
export function WorkerList({
  workers,
  open,
  stop,
  stopAll,
  signIn,
  seeStopSwitch,
  ...words
}: Words &
  Ways & {
    // The newest first.
    workers: readonly Worker[];
    open: (id: string) => void;
    // Absent, nothing offers to stop one, or all.
    stop?: (id: string) => void;
    stopAll?: () => void;
  }) {
  const { workerSay } = words;
  const now = useNow(workers.some((worker) => worker.state === "working"));
  const [all, setAll] = useState(false);
  const working = workers.filter(atWork);
  const ended = workers.filter((worker) => !atWork(worker));
  const shown = all ? ended : ended.slice(0, ENDED_SHOWN);
  if (workers.length === 0) return null;
  const rows = (list: readonly Worker[]) => (
    <ul className="flex flex-col">
      {list.map((worker) => (
        <Row
          key={worker.id}
          worker={worker}
          now={now}
          open={() => open(worker.id)}
          stop={stop && atWork(worker) ? () => stop(worker.id) : undefined}
          way={wayOf(worker, { signIn, seeStopSwitch }, workerSay)}
          {...words}
        />
      ))}
    </ul>
  );
  return (
    <div className="flex flex-col gap-6">
      {working.length > 0 && (
        <Group
          title={workerSay("worker.list")}
          count={working.length}
          action={
            stopAll && (
              <Confirm
                trigger={
                  <Button
                    type="button"
                    variant="outline"
                    size="sm"
                    aria-label={workerSay("worker.stopAllNamed")}
                    className="px-2.5 max-md:h-11"
                  >
                    {workerSay("worker.stopAll")}
                  </Button>
                }
                title={workerSay("worker.stopAll.title", {
                  count: working.length,
                })}
                line={workerSay("worker.stopAll.line")}
                cancel={workerSay("worker.cancel")}
                act={workerSay("worker.stopAll")}
                confirm={stopAll}
              />
            )
          }
        >
          {rows(working)}
        </Group>
      )}
      {ended.length > 0 && (
        <Group title={workerSay("worker.ended")} count={ended.length}>
          {rows(shown)}
          {shown.length < ended.length && (
            <Button
              type="button"
              variant="ghost"
              size="sm"
              className="self-start text-muted-foreground max-md:h-11"
              onClick={() => setAll(true)}
            >
              {workerSay("worker.more")}
            </Button>
          )}
        </Group>
      )}
    </div>
  );
}

function Group({
  title,
  count,
  action,
  children,
}: {
  title: string;
  count: number;
  action?: React.ReactNode;
  children: React.ReactNode;
}) {
  return (
    <section aria-label={title} className="flex flex-col">
      <div className="flex min-h-7.5 items-center justify-between gap-2 px-2">
        <h3 className="text-xs font-medium text-muted-foreground">
          {title}
          <span className="ml-1.5 font-normal tabular-nums">{count}</span>
        </h3>
        {action}
      </div>
      {children}
    </section>
  );
}

function wayOf(
  worker: Worker,
  { signIn, seeStopSwitch }: Ways,
  say: WorkerSay,
) {
  if (worker.state !== "waiting") return undefined;
  if (worker.why === "sign_in" && signIn)
    return { label: say("worker.signIn"), act: () => signIn(worker.id) };
  if (worker.why === "stop_switch" && seeStopSwitch)
    return { label: say("worker.seeStopSwitch"), act: seeStopSwitch };
  return undefined;
}

// A row's time counts whole minutes once it has one.
const rowTime = (ms: number, say: Say) =>
  duration(ms < 60_000 ? ms : Math.floor(ms / 60_000) * 60_000, say);

function Row({
  worker,
  now,
  open,
  stop,
  bot,
  say,
  workerSay,
  time,
  size,
  way,
}: Words & {
  worker: Worker;
  now: number;
  open: () => void;
  stop?: () => void;
  way?: { label: string; act: () => void };
}) {
  const why = whyLine(worker, bot, workerSay, time, size);
  const ms = workedFor(worker, now);
  return (
    <li className="group/worker relative -mx-1">
      <button
        type="button"
        onClick={open}
        className="grid min-h-10 w-full grid-cols-[1rem_minmax(0,1fr)_auto] content-center items-center gap-x-3 rounded-row px-3 py-1.5 text-left text-sm leading-5.5 outline-none group-hover/worker:bg-muted hover:bg-muted focus-visible:ring-3 focus-visible:ring-ring/50 max-md:min-h-12"
      >
        <WorkerMark
          state={worker.state}
          label={workerSay(`worker.state.${worker.state}`, named(bot))}
        />
        <span className="truncate">{worker.name}</span>
        <span
          className={cn(
            "text-xs text-muted-foreground tabular-nums",
            stop &&
              "group-focus-within/worker:invisible group-hover/worker:invisible touch:visible touch:mr-9",
          )}
        >
          {ms >= 1000 && rowTime(ms, say)}
        </span>
        {why && (
          <span
            className={cn(
              "col-span-2 col-start-2 text-xs text-muted-foreground",
              worker.state === "failed" && "text-destructive",
            )}
          >
            {why}
          </span>
        )}
      </button>
      {way && (
        // Under the words, in line with where they start.
        <Button
          type="button"
          variant="outline"
          size="sm"
          className="mb-2.5 ml-10 px-2.5 max-md:h-11"
          onClick={way.act}
        >
          {way.label}
        </Button>
      )}
      {stop && (
        <Button
          type="button"
          variant="outline"
          size="icon-sm"
          aria-label={workerSay("worker.stopNamed", { name: worker.name })}
          title={workerSay("worker.stop")}
          onClick={stop}
          // Out of sight until the row is pointed at or holds the focus;
          // a finger has neither, so it stays there for one.
          className="absolute top-1.5 right-2 opacity-0 group-focus-within/worker:opacity-100 group-hover/worker:opacity-100 touch:opacity-100"
        >
          <SquareIcon aria-hidden className="size-3.5" />
        </Button>
      )}
    </li>
  );
}

/**
 * The line of a chat's work card that says how its workers get on, which
 * opens their list.
 */
export function WorkersLine({
  workers,
  say,
  open,
}: {
  // Those of this work.
  workers: readonly Worker[];
  say: WorkerSay;
  open: () => void;
}) {
  if (workers.length === 0) return null;
  const done = workers.filter((worker) => !atWork(worker)).length;
  const state = done === workers.length ? "done" : "working";
  return (
    <button
      type="button"
      onClick={open}
      className="flex min-h-8 w-full items-center gap-2 rounded-row px-2 text-left text-sm outline-none hover:bg-muted focus-visible:ring-3 focus-visible:ring-ring/50 max-md:min-h-11"
    >
      <WorkerMark state={state} label={say(`worker.state.${state}`)} />
      <span className="min-w-0 truncate font-medium">
        {say("worker.split")}
      </span>
      <span className="flex-1 shrink-0 text-xs whitespace-nowrap text-muted-foreground">
        {say("worker.split.count", { count: workers.length, done })}
      </span>
      <ChevronRightIcon
        aria-hidden
        className="size-4 shrink-0 text-muted-foreground"
      />
    </button>
  );
}

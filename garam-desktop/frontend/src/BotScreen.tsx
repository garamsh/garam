import { Button } from "@garam/design/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@garam/design/ui/dropdown-menu";
import { ChevronLeftIcon, EllipsisIcon } from "lucide-react";
import { useState } from "react";

import { Dot } from "./Dot";
import { PauseDialog } from "./PauseDialog";
import type { Bot, Core, FinishedTask } from "./place";
import { RestartDialog } from "./RestartDialog";
import { age, clock, stateOf, WORDS } from "./state";
import type { Undoable } from "./Toast";

const OUTCOMES: Record<FinishedTask["outcome"], string> = {
  done: "Done",
  failed: "Failed",
  cancelled: "Cancelled",
  unknown: "Ended",
};

// One Bot of this PC: what it does now, what it did in the last 24
// hours, and its actions, which live in the menu alone.
export function BotScreen({
  name,
  bot,
  now,
  core,
  back,
  changed,
  paused,
}: {
  name: string;
  // Absent where the latest list no longer holds the Bot.
  bot?: Bot;
  now: number;
  core: Core;
  back: () => void;
  // The Bot was changed: the list is read again.
  changed: () => void;
  paused: (done: Undoable) => void;
}) {
  const [asking, setAsking] = useState<"pause" | "restart">();
  const [failure, setFailure] = useState<string>();
  const close = () => setAsking(undefined);
  const start = () => {
    setFailure(undefined);
    core.start(name).then(changed, (error: unknown) => {
      setFailure(error instanceof Error ? error.message : String(error));
    });
  };
  return (
    <>
      <button
        type="button"
        onClick={back}
        className="flex items-center gap-1 self-start text-sm text-muted-foreground hover:text-foreground"
      >
        <ChevronLeftIcon aria-hidden className="size-4" />
        This PC
      </button>
      <div className="flex items-start gap-3">
        <div className="min-w-0 flex-1">
          <h1 className="truncate text-2xl font-bold tracking-tight">{name}</h1>
          <p className="text-sm text-muted-foreground">
            {[bot?.role, "on this PC"].filter(Boolean).join(" · ")}
          </p>
        </div>
        {bot && (
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <Button variant="outline" size="icon" aria-label="Actions">
                <EllipsisIcon aria-hidden />
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end" className="w-56">
              {bot.stopped ? (
                <DropdownMenuItem onSelect={start}>Resume</DropdownMenuItem>
              ) : (
                <>
                  {bot.stopping && (
                    <DropdownMenuItem onSelect={start}>
                      Don’t pause
                    </DropdownMenuItem>
                  )}
                  <DropdownMenuItem onSelect={() => setAsking("restart")}>
                    Restart…
                  </DropdownMenuItem>
                  <DropdownMenuItem onSelect={() => setAsking("pause")}>
                    Pause…
                  </DropdownMenuItem>
                  <DropdownMenuSeparator />
                  <DropdownMenuLabel className="font-normal">
                    Pausing and restarting ask first.
                  </DropdownMenuLabel>
                </>
              )}
            </DropdownMenuContent>
          </DropdownMenu>
        )}
      </div>
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {failure}
        </p>
      )}
      {bot ? (
        <>
          <Now bot={bot} now={now} />
          <Today bot={bot} openLink={core.openLink} />
          {asking === "pause" && (
            <PauseDialog
              bot={bot}
              now={now}
              stop={(mode) => core.stop(name, mode)}
              close={close}
              paused={paused}
            />
          )}
          {asking === "restart" && (
            <RestartDialog
              bot={bot}
              now={now}
              restart={() => core.restart(name)}
              close={() => {
                close();
                changed();
              }}
            />
          )}
        </>
      ) : (
        <p className="text-sm text-muted-foreground">
          This bot is no longer on this PC.
        </p>
      )}
    </>
  );
}

function Now({ bot, now }: { bot: Bot; now: number }) {
  const state = stateOf(bot);
  const { current } = bot.activity;
  return (
    <section
      aria-label="Now"
      className="flex flex-col gap-1 rounded-xl border bg-card px-4 py-3"
    >
      <div className="flex items-center gap-2">
        <Dot kind={state.kind} />
        <span className="text-sm font-semibold">{WORDS[state.kind]}</span>
        {state.since && (
          <span className="ml-auto text-xs text-muted-foreground">
            {age(state.since, now)}
          </span>
        )}
      </div>
      <p className="text-sm first-letter:uppercase">{state.sentence}</p>
      {current && state.kind !== "working" && state.kind !== "pausing" && (
        <p className="text-xs text-muted-foreground">
          Current task: {current.summary}
        </p>
      )}
    </section>
  );
}

function Today({
  bot: {
    activity: { current, finished },
  },
  openLink,
}: {
  bot: Bot;
  openLink: (url: string) => void;
}) {
  return (
    <section className="flex flex-col gap-2">
      <h2 className="px-1 text-sm font-semibold">Today</h2>
      {current || finished.length ? (
        <ul aria-label="Today" className="divide-y rounded-xl border bg-card">
          {current && (
            <Entry time={current.startedAt}>
              <span className="min-w-0 flex-1">{current.summary}</span>
              <span className="rounded-full bg-info/10 px-2 text-xs font-medium text-info">
                now
              </span>
            </Entry>
          )}
          {finished.map((task) => (
            <Entry
              key={`${task.finishedAt} ${task.summary}`}
              time={task.finishedAt}
            >
              <span className="min-w-0 flex-1">
                {task.summary}
                {task.links?.map((link) => (
                  <a
                    key={link.url}
                    href={link.url}
                    onClick={(event) => {
                      event.preventDefault();
                      openLink(link.url);
                    }}
                    className="ml-2 font-semibold underline-offset-4 hover:underline"
                  >
                    {link.title || link.url}
                  </a>
                ))}
              </span>
              <span
                className={`text-xs ${task.outcome === "failed" ? "text-danger" : "text-muted-foreground"}`}
              >
                {OUTCOMES[task.outcome]}
              </span>
            </Entry>
          ))}
        </ul>
      ) : (
        <p className="px-1 text-xs text-muted-foreground">
          No tasks in the last 24 hours.
        </p>
      )}
    </section>
  );
}

function Entry({
  time,
  children,
}: {
  time: string;
  children: React.ReactNode;
}) {
  return (
    <li className="flex items-baseline gap-3 px-4 py-3 text-sm">
      <time
        dateTime={time}
        className="w-11 shrink-0 font-mono text-[12.5px] text-muted-foreground"
      >
        {clock(time)}
      </time>
      {children}
    </li>
  );
}

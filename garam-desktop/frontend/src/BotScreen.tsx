import { Button } from "@garam/design/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@garam/design/ui/dropdown-menu";
import {
  Tabs,
  TabsContent,
  TabsList,
  TabsTrigger,
} from "@garam/design/ui/tabs";
import { EllipsisIcon } from "lucide-react";
import { useEffect, useState } from "react";

import { Automations } from "./Automations";
import { BotConnectors } from "./BotConnectors";
import { BotInstructions } from "./BotInstructions";
import { BotLookSetting } from "./BotLookSetting";
import { ClaudeLogin } from "./ClaudeLogin";
import { Dot } from "./Dot";
import { EngineSetting } from "./EngineSetting";
import { HubAvatar } from "./HubAvatar";
import { message } from "./message";
import { ModelSetting } from "./ModelSetting";
import { PauseDialog } from "./PauseDialog";
import { type Bot, type Core, type FinishedTask, StopMode } from "./place";
import { RestartDialog } from "./RestartDialog";
import { StarButton } from "./StarButton";
import { age, clock, stateOf, waitsForModel, WORDS } from "./state";
import { TaskSummary } from "./TaskSummary";
import type { Undoable } from "./Toast";
import { WorkspaceKindSetting } from "./WorkspaceKindSetting";

const OUTCOMES: Record<FinishedTask["outcome"], string> = {
  done: "Done",
  failed: "Failed",
  cancelled: "Cancelled",
  unknown: "Ended",
};

// One Bot of this PC: what it does now, what it did in the last 24
// hours, and its actions: Resume on a paused one's card, the rest in
// the menu.
export function BotScreen({
  name,
  bot,
  now,
  core,
  changed,
  paused,
}: {
  name: string;
  // Absent where the latest list no longer holds the Bot.
  bot?: Bot;
  now: number;
  core: Core;
  // The Bot was changed: the list is read again.
  changed: () => void;
  paused: (done: Undoable) => void;
}) {
  const [asking, setAsking] = useState<"pause" | "stop-now" | "restart">();
  const [failure, setFailure] = useState<string>();
  // A change of the bot waits for its task, as the core holds it.
  const [pending, setPending] = useState(false);
  useEffect(() => {
    core.changePending(name).then(setPending, () => setPending(false));
  }, [core, name, bot]);
  const cancelChange = () => {
    setFailure(undefined);
    core.cancelChange(name).then(
      () => {
        setPending(false);
        changed();
      },
      (error: unknown) => setFailure(message(error)),
    );
  };
  const close = () => setAsking(undefined);
  const start = () => {
    setFailure(undefined);
    core.start(name).then(changed, (error: unknown) => {
      setFailure(message(error));
    });
  };
  return (
    <>
      <div className="flex items-start gap-3">
        <HubAvatar id={name} size={48} />
        <div className="min-w-0 flex-1">
          <h1 className="truncate text-2xl font-bold tracking-tight">{name}</h1>
          <p className="text-sm text-muted-foreground">
            {[bot?.role, "on this PC"].filter(Boolean).join(" · ")}
          </p>
        </div>
        <StarButton kind="bot" id={name} name={name} />
        {bot && !bot.stopped && (
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <Button variant="outline" size="icon" aria-label="Actions">
                <EllipsisIcon aria-hidden />
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end" className="w-56">
              {bot.stopping && (
                <DropdownMenuItem onSelect={start}>
                  Don’t pause
                </DropdownMenuItem>
              )}
              <DropdownMenuItem onSelect={() => setAsking("pause")}>
                Pause…
              </DropdownMenuItem>
              <DropdownMenuItem onSelect={() => setAsking("restart")}>
                Restart…
              </DropdownMenuItem>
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
          <Tabs defaultValue="overview" className="gap-4">
            <TabsList variant="line">
              <TabsTrigger value="overview">Overview</TabsTrigger>
              <TabsTrigger value="instructions">Instructions</TabsTrigger>
              <TabsTrigger value="connectors">Connectors</TabsTrigger>
              <TabsTrigger value="automations">Automations</TabsTrigger>
            </TabsList>
            <TabsContent value="overview" className="flex flex-col gap-4">
              <BotLookSetting core={core} id={name} saved={changed} />
              <Now
                bot={bot}
                now={now}
                resume={start}
                pending={pending}
                cancelChange={cancelChange}
                stopNow={() => setAsking("stop-now")}
              />
              {waitsForModel(bot) && <ClaudeLogin core={core} waiting />}
              <EngineSetting
                key={name}
                core={core}
                bot={bot}
                now={now}
                changed={changed}
              />
              <ModelSetting
                key={name}
                core={core}
                bot={bot}
                now={now}
                changed={changed}
              />
              <WorkspaceKindSetting
                key={`kind-${name}`}
                core={core}
                bot={bot}
                now={now}
                changed={changed}
              />
              <Today bot={bot} openLink={core.openLink} />
            </TabsContent>
            {/* Kept mounted, so an edit not yet saved survives a tab switch. */}
            <TabsContent
              value="instructions"
              forceMount

              className="data-[state=inactive]:hidden"
            >
              <BotInstructions core={core} bot={bot} changed={changed} />
            </TabsContent>
            <TabsContent value="connectors">
              <BotConnectors core={core} bot={name} />
            </TabsContent>
            <TabsContent value="automations">
              <Automations core={core} bot={name} />
            </TabsContent>
          </Tabs>
          {asking === "pause" && (
            <PauseDialog
              bot={bot}
              now={now}
              stop={(mode) => core.stop(name, mode)}
              close={close}
              paused={paused}
            />
          )}
          {asking === "stop-now" && (
            <PauseDialog
              bot={bot}
              now={now}
              stop={(mode) => core.stop(name, mode)}
              close={close}
              paused={paused}
              initial={StopMode.StopNow}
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
        <>
          <BotLookSetting core={core} id={name} saved={changed} />
          <p className="text-sm text-muted-foreground">
            This bot is no longer on this PC.
          </p>
        </>
      )}
    </>
  );
}

function Now({
  bot,
  now,
  resume,
  pending,
  cancelChange,
  stopNow,
}: {
  bot: Bot;
  now: number;
  resume: () => void;
  // A change of the bot waits for this task to end.
  pending: boolean;
  cancelChange: () => void;
  stopNow: () => void;
}) {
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
      {state.kind === "pausing" && current && (
        <div className="flex items-center gap-2">
          {pending && (
            <p className="text-xs text-muted-foreground">
              A change to the bot waits for this task to end.
            </p>
          )}
          <div className="ml-auto flex gap-2">
            {pending && (
              <Button size="sm" variant="outline" onClick={cancelChange}>
                Cancel the change
              </Button>
            )}
            <Button size="sm" variant="outline" onClick={stopNow}>
              Stop the task now…
            </Button>
          </div>
        </div>
      )}
      {bot.stopped && (
        <Button size="sm" className="mt-1 self-start" onClick={resume}>
          Resume
        </Button>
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
      {current || finished?.length ? (
        <ul aria-label="Today" className="divide-y rounded-xl border bg-card">
          {current && (
            <Entry time={current.startedAt}>
              <span className="min-w-0 flex-1">{current.summary}</span>
              <span className="rounded-full bg-info/10 px-2 text-xs font-medium text-info">
                now
              </span>
            </Entry>
          )}
          {finished?.map((task) => (
            <Entry
              key={`${task.finishedAt} ${task.summary}`}
              time={task.finishedAt}
            >
              <span className="min-w-0 flex-1">
                <TaskSummary
                  summary={task.summary}
                  links={task.links}
                  openLink={openLink}
                />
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
        className="w-11 shrink-0 text-[12.5px] text-muted-foreground tabular-nums"
      >
        {clock(time)}
      </time>
      {children}
    </li>
  );
}

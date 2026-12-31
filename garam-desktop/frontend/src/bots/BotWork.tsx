import {
  CheckIcon,
  ChevronDownIcon,
  ChevronRightIcon,
  QuoteIcon,
} from "lucide-react";
import { useCallback, useState } from "react";

import { Dot } from "./Dot";
import { EventKind, type HubCore } from "../core/hub";
import { useFormat, useT } from "../i18n";
import { RowsLoading } from "../components/Loading";
import type { Bot, FinishedTask, WorkItem } from "../core/place";
import { dayClock } from "../lib/dayClock";
import { clock, stateOf, taskName } from "./state";
import { TaskSummary } from "./TaskSummary";
import { wokeWords } from "../core/wokeWords";
import { usePolled } from "../lib/usePolled";

// What a bot works on, as its workers and subagents carry it: the task
// in hand with the steps taken so far and the items its workers and
// subagents work on, each with its own steps, what its automations will
// do next, and what it finished. An item can be quoted into the chat
// where quote is given.
export function BotWork({
  core,
  bot,
  quote,
  openLink,
}: {
  core: HubCore;
  bot: Bot;
  // Puts the words of an item into the chat's box.
  quote?: (words: string) => void;
  openLink: (url: string) => void;
}) {
  const t = useT();
  const format = useFormat();
  const [open, setOpen] = useState(false);
  const readEvents = useCallback(
    () => core.conversationEvents(bot.name),
    [core, bot.name],
  );
  const readAutomations = useCallback(() => core.automations(), [core]);
  const readWaiting = useCallback(
    () => core.waiting(bot.name),
    [core, bot.name],
  );
  const { data: events, failure: eventsFailure } = usePolled(readEvents);
  const { data: waiting, failure: waitingFailure } = usePolled(readWaiting);
  const { data: automations, failure: automationsFailure } =
    usePolled(readAutomations);
  const { current, finished } = bot.activity;
  // The items of the bot's workers and subagents, as the daemon reports
  // them (release 0.19.0): those that run are in progress beside the task
  // in hand, and those that ended are done with the finished tasks.
  const items = bot.activity.items ?? [];
  const running = items.filter((item) => item.state === RUNNING);
  const done: Done[] = [
    ...(finished ?? []).map((task) => ({
      key: `${task.finishedAt} ${task.summary}`,
      summary: taskName(task.summary, t),
      at: task.finishedAt,
      failed: task.outcome === "failed",
      links: task.links,
    })),
    ...items
      .filter((item) => item.state !== RUNNING && item.endedAt)
      .map((item) => ({
        key: item.id,
        summary: taskName(item.summary, t),
        at: item.endedAt ?? "",
        failed: item.state === "failed",
        links: undefined,
      })),
  ].sort((a, b) => Date.parse(b.at) - Date.parse(a.at));
  const state = stateOf(
    bot,
    t,
    (at) => clock(at, format.time),
    (at) => dayClock(at, format),
  );
  // The steps of the task in hand: what happened since it started.
  const steps = (events ?? [])
    .filter(
      (event) =>
        current && Date.parse(event.at) >= Date.parse(current.startedAt),
    )
    .sort((a, b) => Date.parse(a.at) - Date.parse(b.at));
  // What comes next: the tasks that wait in the hub for the bot, then
  // its automations by when they fire.
  const next: { id: string; text: string; at?: string }[] = [
    ...(waiting ?? []).map((entry) => ({
      id: entry.id,
      text: entry.woke ? wokeWords(entry.woke, t, format) : entry.body,
    })),
    ...(automations ?? [])
      .filter(
        (one) => one.spec.bot === bot.name && one.spec.on && one.status.nextAt,
      )
      .sort(
        (a, b) =>
          Date.parse(a.status.nextAt ?? "") - Date.parse(b.status.nextAt ?? ""),
      )
      .map((one) => ({
        id: one.id,
        text: one.instruction,
        at: one.status.nextAt ?? undefined,
      })),
  ];
  const failure = eventsFailure ?? waitingFailure ?? automationsFailure;
  const day = (at: string) => {
    const when = new Date(at);
    const days = Math.round(
      (new Date(when).setHours(0, 0, 0, 0) - new Date().setHours(0, 0, 0, 0)) /
        86_400_000,
    );
    const time = format.time(at, { hour: "numeric", minute: "2-digit" });
    if (days === 0) return `${t("work.today")} ${time}`;
    if (days === 1) return `${t("work.tomorrow")} ${time}`;
    return format.date(at, { month: "short", day: "numeric" });
  };
  return (
    <div className="flex flex-col gap-5 py-4">
      {failure && (
        <p role="alert" className="px-4 text-xs text-danger">
          {t("work.readFailed", { reason: failure })}
        </p>
      )}
      {!failure && (waiting === undefined || automations === undefined) && (
        <div className="px-2">
          <RowsLoading avatar={false} />
        </div>
      )}
      {waiting !== undefined &&
        automations !== undefined &&
        !current &&
        running.length === 0 &&
        next.length === 0 &&
        done.length === 0 && (
          <p className="px-4 text-sm text-muted-foreground">{t("work.none")}</p>
        )}
      {(current || running.length > 0) && (
        <section
          aria-label={t("work.inProgress")}
          className="flex flex-col gap-0.5"
        >
          <h3 className="px-4 pb-1 text-[13px] font-semibold text-muted-foreground">
            {t("work.inProgress")}
          </h3>
          {current ? (
            <>
              <div className="group mx-2 flex items-center gap-1 rounded-lg hover:bg-muted/50">
                <button
                  type="button"
                  aria-expanded={open}
                  onClick={() => setOpen(!open)}
                  className="flex min-w-0 flex-1 items-center gap-2.5 p-2 text-left text-sm"
                >
                  <Dot kind={state.kind} />
                  <span className="min-w-0 flex-1 truncate">
                    {taskName(current.summary, t)}
                  </span>
                  {open ? (
                    <ChevronDownIcon
                      aria-hidden
                      className="size-3.5 shrink-0 text-muted-foreground"
                    />
                  ) : (
                    <ChevronRightIcon
                      aria-hidden
                      className="size-3.5 shrink-0 text-muted-foreground"
                    />
                  )}
                </button>
                <QuoteButton
                  words={taskName(current.summary, t)}
                  quote={quote}
                />
              </div>
              {open && steps.length > 0 && (
                <ol
                  aria-label={t("work.steps", { count: steps.length })}
                  className="flex flex-col gap-2 py-1 pr-4 pl-9"
                >
                  {steps.map((event) => (
                    <li
                      key={event.id}
                      className="flex items-start gap-2 text-[13px]"
                    >
                      <CheckIcon
                        aria-hidden
                        className="mt-0.5 size-3.5 shrink-0 text-ok"
                      />
                      <span className="min-w-0 flex-1 [overflow-wrap:anywhere]">
                        {event.kind === EventKind.EventToolUse
                          ? t("work.stepTool", { tool: event.tool ?? "" })
                          : event.kind === EventKind.EventWorkerStart
                            ? t("work.stepStart")
                            : t("work.stepAnswer", {
                                name: event.sender,
                                body: event.body ?? "",
                              })}
                      </span>
                    </li>
                  ))}
                </ol>
              )}
            </>
          ) : null}
          {running.map((item) => (
            <ItemRow key={item.id} item={item} quote={quote} />
          ))}
        </section>
      )}
      {next.length > 0 && (
        <section
          aria-label={t("work.upNext")}
          className="flex flex-col gap-0.5"
        >
          <h3 className="px-4 pb-1 text-[13px] font-semibold text-muted-foreground">
            {t("work.upNext")}
          </h3>
          <ul>
            {next.map((one) => (
              <li
                key={one.id}
                className="group flex items-center gap-2.5 px-4 py-1.5 text-sm hover:bg-muted/50"
              >
                <span
                  aria-hidden
                  className="size-2 shrink-0 rounded-full border-[1.5px] border-muted-foreground"
                />
                <span className="min-w-0 flex-1 truncate">{one.text}</span>
                {one.at && (
                  <time
                    dateTime={one.at}
                    className="text-xs text-muted-foreground"
                  >
                    {day(one.at)}
                  </time>
                )}
                <QuoteButton words={one.text} quote={quote} />
              </li>
            ))}
          </ul>
        </section>
      )}
      {done.length > 0 && (
        <section aria-label={t("work.done")} className="flex flex-col gap-0.5">
          <h3 className="px-4 pb-1 text-[13px] font-semibold text-muted-foreground">
            {t("work.done")}
          </h3>
          <ul>
            {done.map((one) => (
              <li
                key={one.key}
                className="group flex items-center gap-2.5 px-4 py-1.5 text-sm hover:bg-muted/50"
              >
                <CheckIcon
                  aria-hidden
                  className={`size-3.5 shrink-0 ${one.failed ? "text-danger" : "text-ok"}`}
                />
                <span className="min-w-0 flex-1 truncate">
                  <TaskSummary
                    summary={one.summary}
                    links={one.links}
                    openLink={openLink}
                  />
                </span>
                {one.failed && (
                  <span className="text-xs text-danger">
                    {t("botScreen.failed")}
                  </span>
                )}
                <time
                  dateTime={one.at}
                  className="text-xs text-muted-foreground tabular-nums"
                >
                  {clock(one.at, format.time)}
                </time>
                <QuoteButton words={one.summary} quote={quote} />
              </li>
            ))}
          </ul>
        </section>
      )}
    </div>
  );
}

// The state of an item that has not ended (interface 12's ACT-9).
const RUNNING = "running";

// One line of Done: a finished task or an ended item.
interface Done {
  key: string;
  summary: string;
  at: string;
  failed: boolean;
  links: FinishedTask["links"];
}

// An item a worker or subagent of the bot works on, which unfolds the
// tools it called so far.
function ItemRow({
  item,
  quote,
}: {
  item: WorkItem;
  quote?: (words: string) => void;
}) {
  const t = useT();
  const [open, setOpen] = useState(false);
  const steps = item.steps ?? [];
  return (
    <>
      <div className="group mx-2 flex items-center gap-1 rounded-lg hover:bg-muted/50">
        <button
          type="button"
          aria-expanded={open}
          onClick={() => setOpen(!open)}
          className="flex min-w-0 flex-1 items-center gap-2.5 p-2 pl-6 text-left text-sm"
        >
          <Dot kind="working" />
          <span className="min-w-0 flex-1 truncate">{item.summary}</span>
          {open ? (
            <ChevronDownIcon
              aria-hidden
              className="size-3.5 shrink-0 text-muted-foreground"
            />
          ) : (
            <ChevronRightIcon
              aria-hidden
              className="size-3.5 shrink-0 text-muted-foreground"
            />
          )}
        </button>
        <QuoteButton words={item.summary} quote={quote} />
      </div>
      {open && steps.length > 0 && (
        <ol
          aria-label={t("work.steps", { count: steps.length })}
          className="flex flex-col gap-2 py-1 pr-4 pl-13"
        >
          {steps.map((tool, i) => (
            <li
              // A tool may be called more than once, so its place keys it.
              key={i}
              className="flex items-start gap-2 text-[13px]"
            >
              <CheckIcon
                aria-hidden
                className="mt-0.5 size-3.5 shrink-0 text-ok"
              />
              <span className="min-w-0 flex-1 [overflow-wrap:anywhere]">
                {t("work.stepTool", { tool })}
              </span>
            </li>
          ))}
        </ol>
      )}
    </>
  );
}

function QuoteButton({
  words,
  quote,
}: {
  words: string;
  quote?: (words: string) => void;
}) {
  const t = useT();
  if (!quote) return null;
  return (
    <button
      type="button"
      aria-label={`${t("work.quote")}: ${words}`}
      title={t("work.quote")}
      onClick={() => quote(words)}
      className="flex size-6 shrink-0 items-center justify-center rounded-md text-muted-foreground opacity-50 group-focus-within:opacity-100 group-hover:opacity-100 hover:bg-muted focus-visible:opacity-100"
    >
      <QuoteIcon aria-hidden className="size-3.5" />
    </button>
  );
}

import { KeyRoundIcon, MessageCircleIcon, PlugIcon } from "lucide-react";
import type { ReactNode } from "react";

import { Button } from "../../ui/button";
import { PanelHead } from "../panel";
import { duration, lasted, stepText, useNow, type WorkStep } from "../work";
import { WorkMark } from "../work-mark";
import type { Say } from "../words";
import { Confirm } from "./confirm";
import { WorkerMark } from "./mark";
import {
  atWork,
  workedFor,
  type WorkerDetail,
  type WorkerGiven,
  type WorkerQuestion,
} from "./model";
import { named, type WorkerSay, whyLine } from "./words";

interface Words {
  bot: string;
  say: Say;
  workerSay: WorkerSay;
  time: (at: string) => string;
}

/**
 * One worker in the panel: how it stands, the work it was given, how it
 * got on, what it asked and was answered, and the names of what it was
 * handed. The person stops it here and speaks of it to the lead bot;
 * nothing here writes to the worker.
 */
export function WorkerView({
  worker,
  stop,
  tell,
  removeFiles,
  unknown = false,
  close,
  closeLabel,
  size,
  ...words
}: Words & {
  worker: WorkerDetail;
  // Each absent where the app cannot do it, and then not offered.
  stop?: () => void;
  // Puts the worker over the box of the chat's next message.
  tell?: () => void;
  // Deletes the unsaved files it left.
  removeFiles?: () => void;
  // Not all of what was left could be looked at, so no size is said.
  unknown?: boolean;
  close: () => void;
  closeLabel: string;
  // A size in bytes as the screen says one.
  size: (bytes: number) => string;
}) {
  const { bot, say, workerSay, time } = words;
  const ticking =
    worker.state === "working" ||
    worker.steps.some((step) => step.state === "running");
  const now = useNow(ticking);
  const why = whyLine(worker, bot, workerSay, time, size);
  const secrets = worker.given.filter((one) => one.kind === "secret");
  const others = worker.given.filter((one) => one.kind !== "secret");
  const state = workerSay(`worker.state.${worker.state}`, named(bot));
  return (
    <>
      <PanelHead title={worker.name} close={close} closeLabel={closeLabel} />
      <div className="flex min-h-0 flex-1 flex-col gap-6 overflow-y-auto px-3 py-5 text-sm max-md:px-2">
        <div className="px-2">
          <div className="flex min-h-7 items-center gap-2.5">
            <WorkerMark state={worker.state} label={state} />
            <span>{state}</span>
            <span className="text-muted-foreground tabular-nums">
              {duration(workedFor(worker, now), say)}
            </span>
            {stop && atWork(worker) && (
              <Button
                type="button"
                variant="outline"
                size="sm"
                className="ml-auto px-2.5 max-md:h-11"
                onClick={stop}
              >
                {workerSay("worker.stop")}
              </Button>
            )}
            {removeFiles && !atWork(worker) && worker.kept !== undefined && (
              <Confirm
                trigger={
                  <Button
                    type="button"
                    variant="outline"
                    size="sm"
                    className="ml-auto px-2.5 max-md:h-11"
                  >
                    {workerSay("worker.delete")}
                  </Button>
                }
                title={workerSay("worker.delete.title", { name: worker.name })}
                line={
                  unknown
                    ? workerSay("worker.delete.unknown")
                    : workerSay("worker.delete.line", {
                        size: size(worker.kept),
                      })
                }
                cancel={workerSay("worker.cancel")}
                act={workerSay("worker.delete")}
                confirm={removeFiles}
              />
            )}
          </div>
          {why && worker.state !== "asking" && (
            <p className="mt-1 text-xs text-muted-foreground">{why}</p>
          )}
        </div>
        <Part title={workerSay("worker.work")}>
          <p className="px-2 leading-5.5 break-words whitespace-pre-wrap">
            {worker.work}
          </p>
        </Part>
        <Progress
          steps={worker.steps}
          questions={worker.questions}
          now={now}
          {...words}
        />
        {worker.result && (
          <Part title={workerSay("worker.result")}>
            <p className="px-2 leading-5.5 break-words whitespace-pre-wrap">
              {worker.result}
            </p>
          </Part>
        )}
        <Chips title={workerSay("worker.secrets")} given={secrets} />
        <Chips title={workerSay("worker.connectors")} given={others} />
      </div>
      {tell && worker.state !== "dismissed" && (
        <div className="shrink-0 border-t px-5 py-4">
          <Button
            type="button"
            variant="outline"
            size="lg"
            className="h-10 w-full max-md:h-11"
            onClick={tell}
          >
            <MessageCircleIcon aria-hidden />
            {workerSay("worker.tell", named(bot))}
          </Button>
        </div>
      )}
    </>
  );
}

function Part({ title, children }: { title: string; children: ReactNode }) {
  return (
    <section aria-label={title} className="flex flex-col">
      <h3 className="flex min-h-7.5 items-center px-2 text-xs font-medium text-muted-foreground">
        {title}
      </h3>
      {children}
    </section>
  );
}

// A mark, what happened and how long or when, with more under the words.
function Entry({
  mark,
  title,
  at,
  children,
}: {
  mark: ReactNode;
  title: ReactNode;
  at: string;
  children?: ReactNode;
}) {
  return (
    <li className="grid grid-cols-[1rem_minmax(0,1fr)_auto] items-center gap-x-3 leading-5.5">
      {mark}
      <span className="truncate">{title}</span>
      <span className="text-xs text-muted-foreground tabular-nums">{at}</span>
      {children && (
        <div className="col-span-2 col-start-2 break-words">{children}</div>
      )}
    </li>
  );
}

// The steps and the questions in the order they came.
function Progress({
  steps,
  questions,
  now,
  bot,
  say,
  workerSay,
  time,
}: Words & {
  steps: readonly WorkStep[];
  questions: readonly WorkerQuestion[];
  now: number;
}) {
  if (steps.length === 0 && questions.length === 0) return null;
  const entries = [
    ...steps.map((step) => ({ at: step.startedAt, step, question: undefined })),
    ...questions.map((question) => ({
      at: question.asked,
      step: undefined,
      question,
    })),
  ].sort((a, b) => Date.parse(a.at) - Date.parse(b.at));
  return (
    <Part title={workerSay("worker.progress")}>
      <ul className="flex flex-col gap-3 px-2">
        {entries.map(({ step, question }) => {
          if (question)
            return (
              <Entry
                key={question.id}
                mark={
                  <MessageCircleIcon
                    aria-hidden
                    className="size-4 text-muted-foreground"
                  />
                }
                title={workerSay("worker.question", named(bot))}
                at={time(question.asked)}
              >
                <p className="whitespace-pre-wrap">{question.text}</p>
                {question.answer && (
                  <p className="whitespace-pre-wrap">
                    <span className="font-semibold">{bot}</span>{" "}
                    {question.answer}
                  </p>
                )}
              </Entry>
            );
          const { title, target } = stepText(step, say);
          return (
            <Entry
              key={step.id}
              mark={<WorkMark state={step.state} say={say} />}
              title={
                <>
                  {title}
                  {target && (
                    <span className="ml-2 text-xs text-muted-foreground">
                      {target}
                    </span>
                  )}
                </>
              }
              at={duration(lasted(step, now), say)}
            />
          );
        })}
      </ul>
    </Part>
  );
}

// Names only: a value is never given to a screen.
function Chips({
  title,
  given,
}: {
  title: string;
  given: readonly WorkerGiven[];
}) {
  if (given.length === 0) return null;
  return (
    <Part title={title}>
      <ul className="flex flex-wrap gap-1.5 px-2">
        {given.map((one) => {
          const Icon = one.kind === "secret" ? KeyRoundIcon : PlugIcon;
          return (
            <li
              key={one.id}
              className="flex h-7 max-w-full items-center gap-1.5 rounded-lg bg-muted px-2 text-xs"
            >
              <Icon
                aria-hidden
                className="size-3.5 shrink-0 text-muted-foreground"
              />
              <span className="truncate">{one.name}</span>
            </li>
          );
        })}
      </ul>
    </Part>
  );
}

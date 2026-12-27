import { Fragment, type ReactNode } from "react";

import {
  inboxDone,
  InboxDoneLabel,
  InboxGroupHeading,
  InboxInitial,
  InboxRule,
  OrgBadge,
} from "../components/inbox";
import type { Task } from "../cowork/port/model";
import type { AnsweredLook } from "../lib/bot-look";
import { orgColor } from "../lib/org-color";
import { Button } from "../ui/button";
import { partyOf } from "./party";
import { InboxListRow, type RowAction } from "./row";
import { StageGlyph } from "./stage-glyph";
import type { Word } from "./words";

// What the list takes of the app for each row.
interface RowGiven {
  t: (word: Word) => string;
  keyOf: (task: Task) => string;
  // Who the signed-in person is in the task's organization, where
  // known.
  viewer: (task: Task) => string | undefined;
  // The name of the organization or space the task is in.
  spaceName: (task: Task) => string;
  // `look` is the one garam answered with the bot.
  botAvatar: (bot: string, look?: AnsweredLook | null) => ReactNode;
  // Draws a row's face with how its party stands, where the app knows
  // it.
  face?: (
    task: Task,
    party: { id: string; bot: boolean },
    avatar: ReactNode,
  ) => ReactNode;
  when: (at: number) => ReactNode;
  // What says more of an open task than why it asks for a look, where
  // the app knows it.
  state?: (task: Task) => string | undefined;
  current?: string;
  // byPointer is false where the keyboard activated the row.
  select: (task: Task, byPointer: boolean) => void;
  // What a row's menu offers; a row with none has no menu.
  actions?: (task: Task) => readonly RowAction[];
}

/**
 * The Inbox's tasks: the open ones under the stage each is at, in the
 * order they are given, and the done ones folded at the end. The app
 * reads them and holds whether the done ones are open.
 */
export function TaskList({
  tasks,
  failed,
  notes,
  loading,
  done,
  ...given
}: RowGiven & {
  // None until the first read answers.
  tasks?: readonly Task[];
  // The read failed, so no list is on its way.
  failed: boolean;
  // What the app says above the list, such as what could not be read.
  notes?: ReactNode;
  loading: ReactNode;
  done: {
    open: boolean;
    toggle: () => void;
    // What opening them does, such as how many there are to show.
    show?: string;
    tasks?: readonly Task[];
    failed?: ReactNode;
    more?: { label: string; load: () => void };
  };
}) {
  const { t } = given;
  const stages = [...new Set((tasks ?? []).map((one) => one.stage))];
  const doneWord = t("cowork.task.stage.done");
  return (
    <div className="flex min-w-0 flex-col">
      {notes}
      <ul aria-label={t("tasks.tasks")} className="flex flex-col">
        {!tasks && !failed && <li>{loading}</li>}
        {tasks?.length === 0 && (
          <li className="px-3 py-2 text-sm text-muted-foreground">
            {t("tasks.noTasks")}
          </li>
        )}
        {stages.map((stage, index) => {
          const of = (tasks ?? []).filter((one) => one.stage === stage);
          const word = t(`cowork.task.stage.${stage}`);
          return (
            <li key={stage} className="flex flex-col">
              {index > 0 && <InboxRule />}
              <InboxGroupHeading
                icon={<StageGlyph stage={stage} />}
                label={word}
                count={of.length}
                yours={stage === "yours"}
              />
              <ul aria-label={word} className="flex flex-col">
                {of.map((task) => {
                  const reason = reasonOf(task);
                  return (
                    <Fragment key={given.keyOf(task)}>
                      <TaskRow
                        {...given}
                        task={task}
                        at={task.last.id ? task.last.at : undefined}
                        reason={
                          given.state?.(task) ?? (reason ? t(reason) : word)
                        }
                      />
                    </Fragment>
                  );
                })}
              </ul>
            </li>
          );
        })}
      </ul>
      {/* Nothing done, nothing to show of it. */}
      {(done.show || done.open) && (
        <>
          {stages.length > 0 && <InboxRule />}
          <button
            type="button"
            aria-expanded={done.open}
            onClick={done.toggle}
            className={inboxDone}
          >
            <InboxDoneLabel
              label={doneWord}
              action={done.open ? t("tasks.hideDone") : done.show}
            />
          </button>
        </>
      )}
      {done.open && (
        <>
          {done.failed}
          {!done.tasks && !done.failed && loading}
          {done.tasks?.length === 0 && (
            <p role="note" className="px-3 py-2 text-sm text-muted-foreground">
              {t("tasks.noDone")}
            </p>
          )}
          <ul aria-label={doneWord} className="flex flex-col pb-2">
            {done.tasks?.map((task) => {
              const answer = task.answered?.answer;
              return (
                <Fragment key={given.keyOf(task)}>
                  <TaskRow
                    {...given}
                    task={task}
                    at={task.doneAt}
                    reason={
                      (answer &&
                        ("label" in answer ? answer.label : answer.words)) ||
                      doneWord
                    }
                  />
                </Fragment>
              );
            })}
          </ul>
          {done.more && (
            <Button
              variant="ghost"
              size="sm"
              onClick={done.more.load}
              className="self-start touch:h-11"
            >
              {done.more.label}
            </Button>
          )}
        </>
      )}
    </div>
  );
}

// Why a row asks for a look, where what the list is told says it. A
// row with none says its stage.
function reasonOf({ stage, questions, last }: Task) {
  if (stage === "doing") return "tasks.row.working";
  if (stage !== "yours") return undefined;
  if (questions > 0) return "tasks.row.decide";
  if (last.move === "return") return "tasks.row.check";
  if (last.move === "assign") return "tasks.row.new";
  return undefined;
}

function TaskRow({
  task,
  at,
  reason,
  t,
  keyOf,
  viewer,
  spaceName,
  botAvatar,
  face,
  when,
  current,
  select,
  actions,
}: RowGiven & { task: Task; at?: number; reason?: string }) {
  const person = viewer(task);
  const who = partyOf(task, person);
  // The person's own name is never said to them.
  const self = who !== undefined && who.id === person;
  const name = !who
    ? undefined
    : self
      ? t("cowork.task.task.myself")
      : who.name || t("tasks.unknownSender");
  const space = spaceName(task);
  const avatar = who?.bot ? (
    botAvatar(who.id, who.look)
  ) : (
    <InboxInitial name={name ?? space} />
  );
  return (
    <li>
      <InboxListRow
        id={keyOf(task)}
        current={current === keyOf(task)}
        open={(byPointer) => select(task, byPointer)}
        actions={actions?.(task)}
        more={t("tasks.more.row")}
        avatar={who && face ? face(task, who, avatar) : avatar}
        title={task.title || t("tasks.untitled")}
        time={at !== undefined && when(at)}
        sender={self ? undefined : name}
        organization={space}
        affiliation={
          task.org && space && space !== name ? (
            <OrgBadge name={space} tint={orgColor(task.org)} />
          ) : undefined
        }
        reason={reason}
      />
    </li>
  );
}

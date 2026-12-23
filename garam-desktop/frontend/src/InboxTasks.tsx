import {
  InboxDetailHead,
  InboxDoneLabel,
  inboxDone,
  InboxGroupHeading,
  inboxHeadAction,
  InboxRule,
  OrgBadge,
} from "@garam/design/components/inbox";
import { CoworkProvider } from "@garam/design/cowork/env/env";
import type { Question, Stage } from "@garam/design/cowork/port/model";
import { type Refusal, refusalOf } from "@garam/design/cowork/port/port";
import { QuestionCard } from "@garam/design/cowork/task/question";
import { StageIcon } from "@garam/design/cowork/task/stage";
import { TaskFrame } from "@garam/design/cowork/task/task-frame";
import { particles } from "@garam/design/cowork/errand/josa";
import { beginningOf, TaskReply } from "@garam/design/cowork/task/task-window";
import { Button } from "@garam/design/ui/button";
import { useCallback, useEffect, useState } from "react";

import { ownBot } from "./ownBot";
import { sentWhen } from "./sentWhen";
import { OWNER } from "./hub";
import type { CoworkCore } from "./cowork";
import { useFormat, useT } from "./i18n";
import { Avatar, Row } from "./InboxRow";
import { RowsLoading } from "./Loading";
import { TaskErrand } from "./TaskErrand";
import type { Word } from "./messages.en";
import {
  answeredInTime,
  questionModel,
  type InboxTasks,
  type TaskCalls,
} from "./tasks";
import type * as document from "../bindings/github.com/garamsh/garam/garam-desktop/internal/document";
import type { Participant } from "../bindings/github.com/garamsh/garam/garam-desktop/internal/participant";
import { usePolled } from "./usePolled";
import { useTaskScreenEnv } from "./useTaskScreenEnv";

export const taskKey = (task: document.Task) =>
  `task:${task.org ?? ""}/${task.page}`;

const nothingRead = async () => undefined;

// Who the person is in each organization named, by its id; one not read
// yet is left out. In the personal space they are OWNER.
function useViewers(cowork: CoworkCore | undefined, orgs: string) {
  const [viewers, setViewers] = useState<ReadonlyMap<string, string>>(
    () => new Map([["", OWNER]]),
  );
  useEffect(() => {
    if (!cowork || !orgs) return;
    let current = true;
    for (const org of orgs.split(" "))
      cowork
        .coworkSpace(org)
        .people()
        .then(
          (all) => {
            const you = all.find((one) => one.you);
            if (current && you)
              setViewers((was) => new Map(was).set(org, you.id));
          },
          // Its rows name nobody where the name could be the person's.
          () => {},
        );
    return () => {
      current = false;
    };
  }, [cowork, orgs]);
  return viewers;
}

// The tasks that name the person, in every space: the open ones, and
// the done ones once they are asked for. Without tasks, none are read.
export function useInboxTasks(
  calls: TaskCalls | undefined,
  cowork: CoworkCore | undefined,
  // Tasks listed besides those read here, whose readers are named too.
  also: readonly document.Task[] = [],
) {
  const [doneOpen, setDoneOpen] = useState(false);
  const read = useCallback(
    (): Promise<InboxTasks | undefined> =>
      calls ? calls.inbox() : nothingRead(),
    [calls],
  );
  const open = usePolled(read);
  const readDone = useCallback(
    (): Promise<InboxTasks | undefined> =>
      calls && doneOpen ? calls.done() : nothingRead(),
    [calls, doneOpen],
  );
  const done = usePolled(readDone);
  const refresh = useCallback(() => {
    open.refresh();
    done.refresh();
  }, [open.refresh, done.refresh]);
  const viewers = useViewers(
    cowork,
    [
      ...new Set(
        [
          ...(open.data?.tasks ?? []),
          ...(done.data?.tasks ?? []),
          ...also,
        ].flatMap((one) => (one.org ? [one.org] : [])),
      ),
    ]
      .sort()
      .join(" "),
  );
  return { open, done, doneOpen, setDoneOpen, refresh, viewers };
}

type Tasks = ReturnType<typeof useInboxTasks>;

// The name of the space a task or a notice is in.
export function useSpaceName() {
  const t = useT();
  return (of: { org?: string; orgName?: string }) =>
    of.org ? of.orgName || of.org : t("shell.you");
}

// Whom a task is with, as the person `me` is told: whoever asks or
// hands it back where that made it their turn, whoever has it where it
// waits in review on them after another move, whoever gave it where it
// was given to them, and whoever has it where they gave it. It is never
// the person: none for a task that is theirs alone, or before `me` is
// known.
function partyOf(task: document.Task, me: string | undefined) {
  if (task.stage === "yours") {
    // The latest move names the other side only where it put the
    // question: an answer or a change may be the person's own.
    const asked = task.last.move === "ask" || task.last.move === "return";
    const other = asked
      ? task.last.by
      : task.status === "review"
        ? task.assignee
        : task.requestedBy.id === task.assignee.id
          ? undefined
          : task.requestedBy;
    return other && other.id !== me ? other : undefined;
  }
  // A task not taken up that were the person's would be their turn.
  if (task.stage === "delivered") return task.assignee;
  if (!me) return undefined;
  const other = task.assignee.id === me ? task.requestedBy : task.assignee;
  if (other.id !== me) return other;
  const next = task.stage === "waiting" ? task.next : undefined;
  return next && next.id !== me ? next : undefined;
}

const ROW_STATES: ReadonlySet<string> = new Set([
  "waiting",
  "working",
  "asking",
  "stopped",
]);

// The open tasks under the stage each is at, in the order the core
// answers them, and the done ones folded at the end.
export function TaskRows({
  tasks,
  current,
  open,
  participants,
}: {
  participants: readonly Participant[];
  // narrowed says the list is one organization's.
  tasks: Tasks & { narrowed?: boolean };
  current?: string;
  open: (key: string, byPointer: boolean) => void;
}) {
  const t = useT();
  const format = useFormat();
  const spaceName = useSpaceName();
  const list = tasks.open.data;
  const done = tasks.doneOpen ? tasks.done.data?.tasks : undefined;

  const row = (task: document.Task, at: string | undefined, state: string) => {
    const who = partyOf(task, tasks.viewers.get(task.org ?? ""));
    const name = who && (who.name || t("inbox.unknownSender"));
    return (
      <li key={taskKey(task)}>
        <Row
          current={current === taskKey(task)}
          open={(byPointer) => open(taskKey(task), byPointer)}
          avatar={
            <Avatar
              id={who?.id ?? ""}
              bot={!!who?.bot}
              look={who?.look}
              name={name ?? spaceName(task)}
            />
          }
          title={task.title || t("inbox.untitled")}
          sender={name}
          organization={spaceName(task)}
          org={task.org}
          reason={state}
          sentAt={at}
          when={at && sentWhen(at, new Date(), format)}
        />
      </li>
    );
  };

  // What a bot of the person's is at on a task says more than its stage.
  // Another's bot, and a newer server's state, are told by the stage.
  const errandWord = ({ errand, org }: document.Task) => {
    if (!errand || !ROW_STATES.has(errand.state)) return undefined;
    if (errand.owner.id !== tasks.viewers.get(org ?? "")) return undefined;
    const state =
      errand.question?.kind === "handed_back" && errand.state === "asking"
        ? "handed_back"
        : errand.state;
    const name = ownBot(participants, errand.bot.name)?.name ?? errand.bot.name;
    return t(`errand.row.${state}` as "errand.row.asking", {
      name,
      ga: particles(name).ga,
    });
  };

  const stages = [...new Set((list?.tasks ?? []).map((one) => one.stage))];
  return (
    <>
      {list?.orgsUnread && (
        <p role="status" className="px-3 py-2 text-xs text-muted-foreground">
          {t("inbox.orgTasksUnread")}
        </p>
      )}
      <ul aria-label={t("inbox.tasks")} className="flex flex-col">
        {!list && !tasks.open.failure && (
          <li className="px-2">
            <RowsLoading />
          </li>
        )}
        {list && list.tasks.length === 0 && (
          <li className="px-3 py-2 text-sm text-muted-foreground">
            {t("inbox.noTasks")}
          </li>
        )}
        {stages.map((stage, index) => {
          const of = (list?.tasks ?? []).filter((one) => one.stage === stage);
          const word = t(`cowork.task.stage.${stage}` as Word);
          return (
            <li key={stage} className="flex flex-col">
              {index > 0 && <InboxRule />}
              <InboxGroupHeading
                icon={<StageIcon stage={of[0].stage as Stage} />}
                label={word}
                count={of.length}
                yours={stage === "yours"}
              />
              <ul aria-label={word} className="flex flex-col">
                {of.map((one) =>
                  row(
                    one,
                    one.last.id ? one.last.at : undefined,
                    errandWord(one) ?? word,
                  ),
                )}
              </ul>
            </li>
          );
        })}
      </ul>
      {!!stages.length && <InboxRule />}
      <button
        type="button"
        aria-expanded={tasks.doneOpen}
        onClick={() => tasks.setDoneOpen(!tasks.doneOpen)}
        className={inboxDone}
      >
        <InboxDoneLabel
          label={t("cowork.task.stage.done")}
          action={
            tasks.doneOpen
              ? t("inbox.hideDone")
              : tasks.narrowed
                ? // Only every organization's done tasks are counted.
                  t("inbox.show")
                : list?.counts.done
                  ? t("inbox.showDone", { n: list.counts.done })
                  : undefined
          }
        />
      </button>
      {tasks.doneOpen && (
        <ul
          aria-label={t("cowork.task.stage.done")}
          className="flex flex-col pb-2"
        >
          {!done && !tasks.done.failure && (
            <li className="px-2">
              <RowsLoading />
            </li>
          )}
          {done?.length === 0 && (
            <li className="px-3 py-2 text-sm text-muted-foreground">
              {t("inbox.noDone")}
            </li>
          )}
          {done?.map((one) => {
            const answer = one.answered?.answer;
            return row(
              one,
              one.doneAt ?? undefined,
              answer?.label || answer?.words || t("cowork.task.stage.done"),
            );
          })}
        </ul>
      )}
    </>
  );
}

// The questions of a task to show: the open ones, or else the one that
// was answered last.
function useQuestions(calls: TaskCalls, task: document.Task) {
  const space = task.org ?? "";
  const [read, setRead] = useState<{ of: string; questions: Question[] }>();
  const [failed, setFailed] = useState<Refusal>();
  const of = taskKey(task);
  // What moves a task or its questions.
  const at = `${task.last.id} ${task.questions} ${task.answered?.id ?? ""}`;
  useEffect(() => {
    let current = true;
    answeredInTime(calls.questions(space, task.page)).then(
      (all) => {
        if (!current) return;
        setRead({ of, questions: all.map(questionModel) });
        setFailed(undefined);
      },
      (error: unknown) => current && setFailed(refusalOf(error)),
    );
    return () => {
      current = false;
    };
  }, [calls, of, at]);
  const all = read?.of === of ? read.questions : [];
  const open = all.filter((q) => !q.answer && q.withdrawnAt === undefined);
  const last = all.find((q) => q.id === task.answered?.id);
  return {
    shown: open.length > 0 ? open : last ? [last] : [],
    read: read?.of === of,
    failed,
  };
}

// A task beside the list: what it is, what it asks, and the way to its
// page. An answer picks an answer and runs nothing.
export function TaskPane({
  core,
  task,
  account,
  openCowork,
  openLink,
  changed,
  participants,
  newBot,
  openChat,
  viewer,
}: {
  // Who the person is in the task's space; absent until that is read.
  viewer?: string;
  core: CoworkCore & { tasks: TaskCalls };
  task: document.Task;
  participants: readonly Participant[];
  newBot: () => void;
  // Opens a bot's own chat, by its participant's ID.
  openChat?: (participant: string) => void;
  // Who is signed in; an organization's unsent words are kept by them.
  account?: string;
  openCowork?: (space: string, page: string, comment?: string) => void;
  openLink: (url: string) => void;
  changed: () => void;
}) {
  const t = useT();
  const spaceName = useSpaceName();
  const space = task.org ?? "";
  const env = useTaskScreenEnv({
    core,
    space,
    account,
    openCowork,
    openLink,
  });
  const tasks = env.tasks;
  const { shown, read, failed } = useQuestions(core.tasks, task);
  const [replyAt, setReplyAt] = useState<HTMLDivElement | null>(null);
  const [errandAt, setErrandAt] = useState<HTMLDivElement | null>(null);
  // What the page begins with, read again as the task moves.
  const [beginning, setBeginning] = useState("");
  const port = tasks?.port;
  useEffect(() => {
    let current = true;
    port?.getPage(task.page).then(
      (body) => current && setBeginning(beginningOf(body.blocks)),
      // The card says what is asked without it.
      () => {},
    );
    return () => {
      current = false;
    };
  }, [port, task.page, task.last.id]);
  const [moving, setMoving] = useState(false);
  const [refused, setRefused] = useState<Refusal>();
  const move = async (to: "finish" | "reopen") => {
    if (!tasks) return;
    setMoving(true);
    setRefused(undefined);
    try {
      await tasks.port.moveTask(task.page, { move: to, over: task.last.id });
      changed();
    } catch (error) {
      // Refused where the task has moved since: it is read again.
      setRefused(refusalOf(error));
      changed();
    } finally {
      setMoving(false);
    }
  };
  const problem = refused ?? failed;
  const organization = spaceName(task);
  // The open question that waits for this person, whose answer the box
  // at the foot takes.
  const mine = shown.find(
    (q) => q.yours && !q.answer && q.withdrawnAt === undefined,
  );
  // The bot of an errand that waits for this person's words.
  const botAsks =
    task.errand?.state === "asking" &&
    task.errand.question?.yours &&
    task.errand.question.kind !== "readers"
      ? task.errand.question
      : undefined;
  const who = mine?.by ?? partyOf(task, env.viewer || undefined);
  const name = who ? who.name || t("inbox.unknownSender") : organization;
  const replyTo = who && t("cowork.task.task.replyTo" as Word, { name });
  // Whether the box at the foot holds a comment being written, and the
  // question that came while it did: the box stays the comment's, and
  // that question takes its answer under its own buttons.
  const [writing, setWriting] = useState(false);
  const [keptFor, setKeptFor] = useState<string>();
  const waits = mine?.id ?? botAsks?.id;
  if (writing && waits && keptFor !== waits) setKeptFor(waits);
  const answersBelow = !!waits && !writing && keptFor !== waits;

  return (
    <CoworkProvider env={env}>
      <div className="flex min-h-0 flex-1 flex-col">
        <InboxDetailHead
          avatar={
            <Avatar
              id={who?.id ?? ""}
              bot={!!who?.bot}
              look={who?.look}
              name={name}
              size="head"
            />
          }
          name={name}
          affiliation={
            organization !== name && <OrgBadge name={organization} />
          }
        >
          {/* The button that gives the task to a bot stands here. */}
          <div ref={setErrandAt} className="contents" />
          {openCowork && (
            <Button
              variant="outline"
              size="sm"
              className={inboxHeadAction}
              onClick={() => openCowork(space, task.page)}
            >
              {t("inbox.openInCowork")}
            </Button>
          )}
          {(["finish", "reopen"] as const)
            .filter((to) => task.moves?.includes(to as never))
            .map((to) => (
              <Button
                key={to}
                variant="outline"
                size="sm"
                className={inboxHeadAction}
                disabled={moving}
                onClick={() => void move(to)}
              >
                {t(to === "finish" ? "inbox.finish" : "inbox.reopen")}
              </Button>
            ))}
        </InboxDetailHead>
        <div className="flex min-h-0 flex-1 flex-col overflow-y-auto px-8 py-9 max-md:px-4">
          {beginning && (
            <p className="mb-6 max-w-159 shrink-0 text-read wrap-anywhere whitespace-pre-line text-foreground/90">
              {beginning}
            </p>
          )}
          <div className="shrink-0">
            <TaskFrame
              stage={task.stage as Stage}
              title={task.title || t("inbox.untitled")}
              state={t(`cowork.task.stage.${task.stage}` as Word)}
            >
              {shown.map((question) => (
                <QuestionCard
                  key={question.id}
                  page={task.page}
                  question={question}
                  changed={changed}
                  hug
                  // Another question that waits for them takes its
                  // words under its own buttons.
                  answerIn={
                    answersBelow && question.id === mine?.id
                      ? { place: replyAt, label: replyTo ?? "" }
                      : undefined
                  }
                />
              ))}
            </TaskFrame>
          </div>
          <TaskErrand
            calls={core.tasks}
            task={task}
            participants={participants}
            viewer={viewer}
            newBot={newBot}
            changed={changed}
            buttonAt={errandAt}
            openChat={openChat}
            answerIn={answersBelow && !mine && botAsks ? replyAt : undefined}
          />
          {problem && (
            <p role="alert" className="mt-3 text-xs text-destructive">
              {t(`cowork.task.task.failed.${problem}` as Word)}
            </p>
          )}
        </div>
        <div className="shrink-0 px-8 pb-7 max-md:px-4">
          {answersBelow ? (
            <div ref={setReplyAt} />
          ) : (
            read && (
              <TaskReply
                page={task.page}
                label={replyTo}
                tall
                holds={setWriting}
              />
            )
          )}
        </div>
      </div>
    </CoworkProvider>
  );
}

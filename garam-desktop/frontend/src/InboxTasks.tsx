import { CoworkProvider } from "@garam/design/cowork/env/env";
import type { Question, Stage } from "@garam/design/cowork/port/model";
import { type Refusal, refusalOf } from "@garam/design/cowork/port/port";
import { QuestionCard } from "@garam/design/cowork/task/question";
import { particles } from "@garam/design/cowork/errand/josa";
import { beginningOf, TaskReply } from "@garam/design/cowork/task/task-window";
import { partyOf } from "@garam/design/inbox/party";
import { TaskList } from "@garam/design/inbox/task-list";
import { InboxTaskPane } from "@garam/design/inbox/task-pane";
import { ExternalLinkIcon } from "lucide-react";
import { useCallback, useEffect, useState } from "react";

import { ownBot } from "./ownBot";
import { sentWhen } from "./sentWhen";
import { OWNER } from "./hub";
import type { CoworkCore } from "./coworkCore";
import { useFormat, useT } from "./i18n";
import { HubAvatar } from "./HubAvatar";
import { Avatar, PartyFace } from "./InboxRow";
import { RowsLoading } from "./Loading";
import { TaskErrand } from "./TaskErrand";
import type { Word } from "./messages.en";
import {
  answeredInTime,
  questionModel,
  taskModel,
  type InboxTasks,
  type TaskCalls,
} from "./tasks";
import type * as document from "../bindings/github.com/garamsh/garam/garam-desktop/internal/document";
import type { Participant } from "../bindings/github.com/garamsh/garam/garam-desktop/internal/participant";
import { usePolled } from "./usePolled";
import { useTaskScreenEnv } from "./useTaskScreenEnv";

export const taskKey = (task: { org?: string; page: string }) =>
  `task:${task.org ?? ""}/${task.page}`;

const nothingRead = async () => undefined;

// How long "later" puts a task off.
const LATER_MS = 24 * 60 * 60 * 1000;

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

const ROW_STATES: ReadonlySet<string> = new Set([
  "waiting",
  "working",
  "asking",
  "stopped",
]);

// The shared list's word under this app's name for it, so that one the
// app lacks fails the type check.
type OwnWord<W> = W extends `tasks.${infer Rest}` ? `inbox.${Rest}` : W;

// The open tasks and the done ones, as both apps draw them.
export function TaskRows({
  tasks,
  current,
  open,
  participants,
  openCowork,
  standingOf,
}: {
  openCowork?: (space: string, page: string) => void;
  standingOf?: (org: string | undefined, who: string) => string | undefined;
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

  // What a bot of the person's is at on a task says more than why it
  // asks for a look. Another's bot, and a newer server's state, do not.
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
  const errands = new Map(
    (list?.tasks ?? []).map((one) => [taskKey(one), errandWord(one)]),
  );

  return (
    <TaskList
      t={(word) =>
        t(word.replace(/^tasks\./, "inbox.") as OwnWord<typeof word>)
      }
      keyOf={taskKey}
      viewer={(task) => tasks.viewers.get(task.org)}
      spaceName={spaceName}
      botAvatar={(id, look) => <HubAvatar id={id} look={look} size={36} />}
      face={(task, party, avatar) => (
        <PartyFace status={standingOf?.(task.org, party.id)} bot={party.bot}>
          {avatar}
        </PartyFace>
      )}
      when={(at) => {
        const said = new Date(at).toISOString();
        return (
          <time dateTime={said}>{sentWhen(said, new Date(), format)}</time>
        );
      }}
      state={(task) => errands.get(taskKey(task))}
      current={current}
      select={(task, byPointer) => open(taskKey(task), byPointer)}
      actions={(task) =>
        openCowork
          ? [
              {
                key: "cowork",
                label: t("inbox.openInCowork"),
                icon: ExternalLinkIcon,
                quick: true,
                run: () => openCowork(task.org, task.page),
              },
            ]
          : []
      }
      tasks={list?.tasks.map(taskModel)}
      failed={!!tasks.open.failure}
      notes={
        list?.orgsUnread && (
          <p role="status" className="px-3 py-2 text-xs text-muted-foreground">
            {t("inbox.orgTasksUnread")}
          </p>
        )
      }
      loading={
        <div className="px-2">
          <RowsLoading />
        </div>
      }
      done={{
        open: tasks.doneOpen,
        toggle: () => tasks.setDoneOpen(!tasks.doneOpen),
        show:
          tasks.narrowed || list?.orgsUnread
            ? // Only every organization's done tasks are counted, and not
              // where one of them was not read.
              t("inbox.show")
            : list?.counts.done
              ? t("inbox.showDone", { n: list.counts.done })
              : undefined,
        tasks: done?.map(taskModel),
        failed: !!tasks.done.failure,
      }}
    />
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
  standingOf,
}: {
  standingOf?: (org: string | undefined, who: string) => string | undefined;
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
  // Puts the task off for a day, or takes that back.
  const putOff = async () => {
    setMoving(true);
    setRefused(undefined);
    try {
      await (task.later
        ? core.tasks.resume(space, task.page)
        : core.tasks.defer(
            space,
            task.page,
            new Date(Date.now() + LATER_MS).toISOString(),
          ));
      changed();
    } catch (error) {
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
  // The head names whom the task is with, never the person.
  const party = partyOf(taskModel(task), viewer);
  const who = mine?.by ?? (party?.id === viewer ? undefined : party);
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
      <InboxTaskPane
        avatar={
          <PartyFace
            status={standingOf?.(task.org, who?.id ?? "")}
            bot={!!who?.bot}
          >
            <Avatar
              id={who?.id ?? ""}
              bot={!!who?.bot}
              look={who?.look}
              name={name}
              size="head"
            />
          </PartyFace>
        }
        name={name}
        organization={organization}
        // The button that gives the task to a bot stands here.
        lead={<div ref={setErrandAt} className="contents" />}
        actions={[
          ...(openCowork
            ? [
                {
                  key: "cowork",
                  label: t("inbox.openInCowork"),
                  run: () => openCowork(space, task.page),
                },
              ]
            : []),
          ...(["finish", "reopen"] as const)
            .filter((to) => task.moves?.includes(to as never))
            .map((to) => ({
              key: to,
              label: t(to === "finish" ? "inbox.finish" : "inbox.reopen"),
              disabled: moving,
              run: () => void move(to),
            })),
          ...(task.later || task.stage === "yours"
            ? [
                {
                  key: "later",
                  label: t(task.later ? "inbox.resume" : "inbox.later"),
                  disabled: moving,
                  run: () => void putOff(),
                },
              ]
            : []),
        ]}
        beginning={beginning}
        stage={task.stage as Stage}
        title={task.title || t("inbox.untitled")}
        state={t(`cowork.task.stage.${task.stage}` as Word)}
        after={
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
        }
        problem={problem && t(`cowork.task.task.failed.${problem}` as Word)}
        foot={
          answersBelow ? (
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
          )
        }
      >
        {shown.map((question) => (
          <QuestionCard
            key={question.id}
            page={task.page}
            question={question}
            changed={changed}
            hug
            // Another question that waits for them takes its words
            // under its own buttons.
            answerIn={
              answersBelow && question.id === mine?.id
                ? { place: replyAt, label: replyTo ?? "" }
                : undefined
            }
          />
        ))}
      </InboxTaskPane>
    </CoworkProvider>
  );
}

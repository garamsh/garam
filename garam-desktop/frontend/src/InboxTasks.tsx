import { CoworkProvider, type CoworkEnv } from "@garam/design/cowork/env/env";
import type { Word as CoworkWord } from "@garam/design/cowork/env/words";
import type { Question } from "@garam/design/cowork/port/model";
import { type Refusal, refusalOf } from "@garam/design/cowork/port/port";
import { QuestionCard } from "@garam/design/cowork/task/question";
import { Button } from "@garam/design/ui/button";
import { ChevronRightIcon, ChevronUpIcon } from "lucide-react";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";

import { sentWhen } from "./ChatList";
import { portFor } from "./Cowork";
import type { CoworkCore } from "./cowork";
import { useFormat, useLanguage, useT } from "./i18n";
import { Avatar, Row } from "./InboxRow";
import { RowsLoading } from "./Loading";
import type { Word } from "./messages.en";
import { questionModel, type InboxTasks, type TaskCalls } from "./tasks";
import type * as document from "../bindings/github.com/garamsh/garam/garam-desktop/internal/document";
import { usePolled } from "./usePolled";
import { useTaskEnv } from "./useTaskEnv";

// The person's own space is theirs: the core names its owner.
const OWNER = "owner";

export const taskKey = (task: document.Task) =>
  `task:${task.org ?? ""}/${task.page}`;

const nothingRead = async () => undefined;

// The tasks that name the person, in every space: the open ones, and the
// done ones once they are asked for. Without tasks, none are read.
export function useInboxTasks(calls: TaskCalls | undefined) {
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
  return { open, done, doneOpen, setDoneOpen, refresh };
}

type Tasks = ReturnType<typeof useInboxTasks>;

// The name of the space a task or a notice is in.
export function useSpaceName() {
  const t = useT();
  return (of: { org?: string; orgName?: string }) =>
    of.org ? of.orgName || of.org : t("shell.you");
}

// The open tasks under the stage each is at, in the order the core
// answers them, and the done ones folded at the end.
export function TaskRows({
  tasks,
  current,
  open,
}: {
  tasks: Tasks;
  current?: string;
  open: (key: string, byPointer: boolean) => void;
}) {
  const t = useT();
  const format = useFormat();
  const spaceName = useSpaceName();
  const list = tasks.open.data;
  const done = tasks.doneOpen ? tasks.done.data?.tasks : undefined;

  const row = (task: document.Task, at: string | undefined, state: string) => {
    // Who it waits for, and otherwise who asked for it.
    const who =
      task.stage === "waiting"
        ? (task.next ?? task.assignee)
        : task.requestedBy;
    const name = who.name || t("inbox.unknownSender");
    return (
      <li key={taskKey(task)}>
        <Row
          current={current === taskKey(task)}
          open={(byPointer) => open(taskKey(task), byPointer)}
          avatar={<Avatar id={who.id} bot={who.bot} name={name} />}
          title={task.title || t("inbox.untitled")}
          sender={name}
          organization={spaceName(task)}
          reason={state}
          sentAt={at}
          when={at && sentWhen(at, new Date(), format)}
        />
      </li>
    );
  };

  const stages = [...new Set((list?.tasks ?? []).map((one) => one.stage))];
  return (
    <>
      {list?.orgsUnread && (
        <p role="status" className="px-4 py-2 text-xs text-muted-foreground">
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
          <li className="px-4 py-2 text-sm text-muted-foreground">
            {t("inbox.noTasks")}
          </li>
        )}
        {stages.map((stage) => {
          const of = list!.tasks.filter((one) => one.stage === stage);
          const word = t(`cowork.task.stage.${stage}` as Word);
          return (
            <li key={stage}>
              <p className="flex gap-2 px-4 pt-3 pb-1 text-xs font-semibold text-muted-foreground">
                <span>{word}</span>
                <span>{of.length}</span>
              </p>
              <ul aria-label={word} className="flex flex-col">
                {of.map((one) =>
                  row(one, one.last.id ? one.last.at : undefined, word),
                )}
              </ul>
            </li>
          );
        })}
      </ul>
      <button
        type="button"
        aria-expanded={tasks.doneOpen}
        onClick={() => tasks.setDoneOpen(!tasks.doneOpen)}
        className="flex w-full items-center gap-2 px-4 py-3 text-left text-sm text-muted-foreground hover:bg-muted/60"
      >
        <span className="flex-1">{t("cowork.task.stage.done")}</span>
        {!!list?.counts.done && <span>{list.counts.done}</span>}
        {tasks.doneOpen ? (
          <ChevronUpIcon aria-hidden className="size-4" />
        ) : (
          <ChevronRightIcon aria-hidden className="size-4" />
        )}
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
            <li className="px-4 py-2 text-sm text-muted-foreground">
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
    calls.questions(space, task.page).then(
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
  return { shown: open.length > 0 ? open : last ? [last] : [], failed };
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
}: {
  core: CoworkCore & { tasks: TaskCalls };
  task: document.Task;
  // Who is signed in; an organization's unsent words are kept by them.
  account?: string;
  openCowork?: (space: string, page: string) => void;
  openLink: (url: string) => void;
  changed: () => void;
}) {
  const t = useT();
  const { spoken } = useLanguage();
  const space = task.org ?? "";
  const person = space ? account : OWNER;
  const cowork = useMemo(() => core.coworkSpace(space), [core, space]);
  const [people, setPeople] = useState<
    { id: string; name: string; bot: boolean; you?: boolean }[]
  >([]);
  useEffect(() => {
    let current = true;
    // Names fall back to the ones the task carries.
    cowork.people().then(
      (all) => current && setPeople(all),
      () => undefined,
    );
    return () => {
      current = false;
    };
  }, [cowork]);
  const open = useRef<(page: string) => void>(() => {});
  open.current = (page) => openCowork?.(space, page);
  const tasks = useTaskEnv(
    core,
    space,
    open,
    portFor(core, space, account ?? "").getPage,
  );
  const env: CoworkEnv = {
    openExternal: (url) => {
      if (/^(https?|mailto):/i.test(url)) openLink(url);
    },
    t: (word: CoworkWord, vars) => t(`cowork.ui.${word}` as Word, vars),
    lang: spoken,
    viewer: space === "" ? OWNER : (people.find((one) => one.you)?.id ?? ""),
    signedIn: person ? { person, org: space } : undefined,
    tasks,
    people: people.map(({ id, name, bot }) => ({ id, name, bot })),
    teams: [],
  };
  const { shown, failed } = useQuestions(core.tasks, task);
  const [moving, setMoving] = useState(false);
  const [refused, setRefused] = useState<Refusal>();
  const reopen = async () => {
    setMoving(true);
    setRefused(undefined);
    try {
      await tasks!.port.moveTask(task.page, {
        move: "reopen",
        over: task.last.id,
      });
      changed();
    } catch (error) {
      setRefused(refusalOf(error));
    } finally {
      setMoving(false);
    }
  };
  const problem = refused ?? failed;

  return (
    <CoworkProvider env={env}>
      <div className="flex max-w-3xl flex-col gap-4 overflow-y-auto px-7 py-7">
        <h1 className="screen-title break-words">
          {task.title || t("inbox.untitled")}
        </h1>
        <p className="flex flex-wrap gap-x-3 text-xs text-muted-foreground">
          <span>{t(`cowork.task.stage.${task.stage}` as Word)}</span>
          <span>{t("inbox.taskFrom", { name: task.requestedBy.name })}</span>
          <span>{t("inbox.taskTo", { name: task.assignee.name })}</span>
        </p>
        {shown.map((question) => (
          <div key={question.id} className="rounded-xl border bg-card p-4">
            <QuestionCard
              page={task.page}
              question={question}
              changed={changed}
            />
          </div>
        ))}
        {problem && (
          <p role="alert" className="text-xs text-destructive">
            {t(`cowork.task.task.failed.${problem}` as Word)}
          </p>
        )}
        <div className="flex gap-2">
          {openCowork && (
            <Button
              variant="outline"
              size="sm"
              onClick={() => openCowork(space, task.page)}
            >
              {t("inbox.openInCowork")}
            </Button>
          )}
          {task.moves?.includes("reopen" as never) && (
            <Button
              variant="outline"
              size="sm"
              disabled={moving}
              onClick={() => void reopen()}
            >
              {t("inbox.reopen")}
            </Button>
          )}
        </div>
      </div>
    </CoworkProvider>
  );
}

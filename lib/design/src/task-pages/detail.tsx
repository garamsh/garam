import {
  CheckIcon,
  ChevronDownIcon,
  ChevronRightIcon,
  FileTextIcon,
  RotateCcwIcon,
  XIcon,
} from "lucide-react";
import { type ReactNode, useCallback, useState } from "react";

import { Answers, Ended } from "../arrivals/answers";
import { Documents } from "../arrivals/documents";
import { Face } from "../arrivals/face";
import { Mentions } from "../arrivals/said";
import { EmptyPane } from "../components/empty-pane";
import { Rows } from "../components/rows-loading";
import { useHeld } from "../hooks/use-held";
import { useRead } from "../skills/env";
import { cn } from "../lib/class-names";
import { Button } from "../ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "../ui/dropdown-menu";
import { TaskMenu } from "./actions";
import { called } from "./called";
import { CommentRow } from "./comment";
import { CommentBox } from "./comment-box";
import { Confirm } from "./confirm";
import { DueField } from "./due-field";
import { begin, EditWords, isRewritten, rewritten, type Writing } from "./edit";
import { useEnv } from "./env";
import { History } from "./history";
import type { MoveKind, Question, Sender, TaskDetail } from "./model";
import type { TaskPort } from "./port";
import { StageMark } from "./stage";

/**
 * One task: who has it, what it says, what is asked about it, the pages
 * it links and what was written on it.
 */
export function TaskPage({
  port,
  id,
  stamp,
  busy,
  act,
  give,
  move,
  remove,
  back,
  changed,
  side,
}: {
  // Drawn in a panel beside something, which ✕ closes, where else the
  // task is a page of its own under the list.
  side?: boolean;
  port: TaskPort;
  id: string;
  // Changes when the task is to be read again.
  stamp: number;
  busy: boolean;
  // Runs one change of this task, saying a failure.
  act: (call: () => Promise<void>) => void;
  give: (task: TaskDetail, bot: string) => void;
  move: (task: TaskDetail, to: MoveKind, assignee?: string) => void;
  remove: (task: TaskDetail) => void;
  back: () => void;
  changed: () => void;
}) {
  const env = useEnv();
  const { t, why } = env;
  const load = useCallback(() => port.get(id), [port, id]);
  const read = useRead(load, stamp);
  const task = read.data;
  const title = task ? task.title || t("taskPages.untitled") : "";
  // Held, so what is being written is still here when the task is come
  // back to.
  const about = { org: "", screen: "task-words", id };
  const [writing, setWriting, dropWriting] = useHeld<Writing | undefined>(
    about,
    undefined,
  );
  // What is asked before what was written is dropped.
  const [leaving, setLeaving] = useState<() => void>();
  const leave = (after: () => void) => {
    if (writing && isRewritten(writing)) setLeaving(() => after);
    else after();
  };
  return (
    <div className="flex min-h-0 min-w-0 flex-1 flex-col">
      <header
        className={cn(
          "flex h-13 shrink-0 items-center gap-2 text-sm",
          side ? "pr-3 pl-6" : "pr-6 pl-10",
        )}
      >
        {side ? (
          <span className="flex min-w-0 flex-1 items-center gap-2 text-muted-foreground">
            {task?.source?.kind === "page" && (
              <>
                <FileTextIcon aria-hidden className="size-4 shrink-0" />
                <span className="truncate">{task.source.title}</span>
              </>
            )}
          </span>
        ) : (
          <nav
            aria-label={t("taskPages.crumbs")}
            className="flex min-w-0 flex-1 items-center gap-2"
          >
            <button
              type="button"
              onClick={() => leave(back)}
              className="rounded-sm text-muted-foreground outline-none hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring"
            >
              {t("taskPages.title")}
            </button>
            <ChevronRightIcon
              aria-hidden
              className="size-3.5 text-muted-foreground"
            />
            <span className="truncate">{title}</span>
          </nav>
        )}
        {task && (
          <>
            {task.givable && (
              <Give port={port} give={(bot) => give(task, bot)} />
            )}
            {(["finish", "reopen"] as const)
              .filter((kind) => task.moves.includes(kind))
              .map((kind) => (
                <Button
                  key={kind}
                  variant={side ? "secondary" : "outline"}
                  className={cn(
                    "rounded-row px-3 text-sm",
                    side ? "h-8 font-semibold" : "h-9",
                  )}
                  disabled={busy}
                  aria-busy={busy}
                  onClick={() => move(task, kind)}
                >
                  {kind === "finish" ? (
                    <CheckIcon aria-hidden />
                  ) : (
                    <RotateCcwIcon aria-hidden />
                  )}
                  {t(`taskPages.move.${kind}`)}
                </Button>
              ))}
            <TaskMenu
              task={task}
              without={["finish", "reopen"]}
              move={(to) => move(task, to)}
              remove={() => remove(task)}
              takeBack={
                task.takesBack
                  ? () => act(() => port.takeBack(task))
                  : undefined
              }
              edit={
                task.edits && !writing
                  ? () => setWriting(begin(task))
                  : undefined
              }
            />
          </>
        )}
        {side && (
          <Button
            variant="ghost"
            size="icon"
            aria-label={t("taskPages.close")}
            onClick={() => leave(back)}
          >
            <XIcon />
          </Button>
        )}
      </header>
      <Confirm
        open={!!leaving}
        close={() => setLeaving(undefined)}
        title={t("taskPages.discard.ask")}
        about={t("taskPages.discard.about")}
        no={t("taskPages.discard.keep")}
        yes={t("taskPages.discard.yes")}
        run={() => {
          dropWriting();
          leaving?.();
        }}
      />
      <div
        className={cn(
          "min-h-0 flex-1 overflow-y-auto pb-10",
          side ? "px-6" : "px-8",
        )}
      >
        <div
          className={cn(
            "mx-auto flex w-full max-w-200 flex-col",
            side ? "pt-2" : "pt-7",
          )}
        >
          {!task && !read.failure && (
            <Rows label={t("taskPages.loading")} rows={4} />
          )}
          {!!read.failure && !task && (
            <EmptyPane
              line={t("taskPages.failed")}
              about={why(read.failure)}
              action={{ label: t("taskPages.retry"), run: read.reload }}
            />
          )}
          {task && (
            <>
              {writing ? (
                <EditWords
                  about={about}
                  writing={writing}
                  write={setWriting}
                  save={(now) => port.change(now.over, rewritten(now))}
                  saved={() => {
                    dropWriting();
                    changed();
                  }}
                  cancel={() => leave(dropWriting)}
                />
              ) : (
                <h1
                  className={cn(
                    "mb-4 font-title wrap-anywhere",
                    side ? "text-lg leading-7" : "text-2xl leading-10",
                  )}
                >
                  {title}
                </h1>
              )}
              <dl className="grid grid-cols-[96px_minmax(0,1fr)] border-b pb-4 text-sm">
                <Property name={t("taskPages.column.stage")}>
                  <StageMark stage={task.stage} start={task.start} />
                </Property>
                <Property
                  name={t("taskPages.filter.assignee")}
                  shareAt={task.id}
                >
                  <span className="flex min-w-0 flex-wrap items-center gap-x-4">
                    <span className="flex min-w-0 items-center gap-2">
                      <Assignee port={port} task={task} move={move} />
                      {!!task.helpers?.length && (
                        <span className="text-xs font-semibold text-brand">
                          {t("taskPages.responsible")}
                        </span>
                      )}
                    </span>
                    {task.helpers?.map((one) => (
                      <Who key={one.id} person={one} />
                    ))}
                  </span>
                </Property>
                <Property name={t("taskPages.column.requester")}>
                  <Who person={task.requestedBy} />
                </Property>
                {port.beside !== undefined && (
                  <Property name={t("taskPages.kind")}>
                    {task.personal ? t("taskPages.personal") : port.beside}
                  </Property>
                )}
                {(task.due || task.redates) && (
                  <Property name={t("taskPages.column.due")}>
                    {task.redates ? (
                      <DueField
                        value={task.due ?? ""}
                        disabled={busy}
                        onChange={(day) => act(() => port.setDue(task, day))}
                      />
                    ) : (
                      env.due(task.due!)
                    )}
                  </Property>
                )}
              </dl>
              {task.unreadable ? (
                <p className="pt-4 text-sm text-muted-foreground">
                  {t("taskPages.unreadable")}
                </p>
              ) : (
                !writing &&
                task.text && (
                  <p className="mt-4 text-read leading-7 whitespace-pre-wrap wrap-anywhere">
                    <Mentions text={task.text} />
                  </p>
                )
              )}
              {task.questions.map((question) => (
                <Asked
                  key={question.id}
                  question={question}
                  answer={(answer) => port.answer(task, question.id, answer)}
                  withdraw={() => act(() => port.withdraw(task, question.id))}
                  busy={busy}
                  changed={changed}
                />
              ))}
              {task.moreQuestions && (
                <p className="pt-4 text-sm text-muted-foreground">
                  {t("taskPages.moreQuestions")}
                </p>
              )}
              {env.errand?.(task, changed)}
              {/* A panel has no room for a heading over nothing. */}
              {(!side || task.links.length > 0 || task.writes) && (
                <Documents
                  of={`${task.id} ${task.links.join(" ")}`}
                  load={() => port.documents(task)}
                  open={env.openLink}
                  why={why}
                  remove={
                    task.unlinks
                      ? {
                          label: (name) =>
                            t("taskPages.unlink", { title: name }),
                          run: (link) => act(() => port.unlink(task, link)),
                        }
                      : undefined
                  }
                  words={{
                    loading: t("taskPages.doc.loading"),
                    retry: t("taskPages.retry"),
                    hidden: t("taskPages.doc.hidden"),
                    hiddenMany: (n) =>
                      t("taskPages.doc.hiddenMany", { n: String(n) }),
                  }}
                  head={(count) => (
                    <Heading
                      name={t("taskPages.documents")}
                      count={count}
                      action={
                        task.writes &&
                        env.pickDocument && (
                          <Button
                            variant="outline"
                            className="h-8 rounded-row px-3 text-sm"
                            disabled={busy}
                            onClick={() => {
                              void env.pickDocument?.().then((picked) => {
                                if (picked)
                                  act(() => port.link(task, picked.link));
                              });
                            }}
                          >
                            {t("taskPages.link")}
                          </Button>
                        )
                      }
                    />
                  )}
                />
              )}
              {!!task.history?.length && (
                <>
                  <Heading
                    name={t("taskPages.history")}
                    count={task.history.length}
                  />
                  {task.moreHistory && (
                    <p className="pb-2 text-sm text-muted-foreground">
                      {t("taskPages.moreHistory")}
                    </p>
                  )}
                  <History history={task.history} />
                </>
              )}
              <Heading
                name={t("taskPages.comments")}
                count={task.comments.length}
              />
              {task.comments.map((comment) => (
                <CommentRow
                  key={comment.id}
                  comment={comment}
                  edit={(body) => port.editComment(task, comment.id, body)}
                  remove={() => port.deleteComment(task, comment.id)}
                  changed={changed}
                />
              ))}
              {task.moreComments && (
                <p className="pt-2 text-sm text-muted-foreground">
                  {t("taskPages.moreComments")}
                </p>
              )}
              <CommentBox
                send={(body) => port.comment(task, body)}
                sent={changed}
              />
            </>
          )}
        </div>
      </div>
    </div>
  );
}

function Property({
  name,
  shareAt,
  children,
}: {
  name: string;
  // The task whose share question stands under this value.
  shareAt?: string;
  children: ReactNode;
}) {
  return (
    <>
      <dt className="flex min-h-9 items-center text-muted-foreground">
        {name}
      </dt>
      <dd
        data-share-at={shareAt}
        data-share-side={shareAt && "start"}
        className="flex min-h-9 min-w-0 items-center"
      >
        {children}
      </dd>
    </>
  );
}

function Who({ person }: { person: Sender }) {
  return (
    <span className="flex min-w-0 items-center gap-2">
      <Face sender={person} size={24} />
      <span className="truncate">{person.name}</span>
    </span>
  );
}

// The assignee, and where the reader may give the task on, a menu of
// who else there is.
function Assignee({
  port,
  task,
  move,
}: {
  port: TaskPort;
  task: TaskDetail;
  move: (task: TaskDetail, to: MoveKind, assignee?: string) => void;
}) {
  const { t } = useEnv();
  if (!task.moves.includes("assign")) return <Who person={task.assignee} />;
  return (
    <Pick
      load={() => port.people(task.personal)}
      none=""
      choose={(person) => move(task, "assign", person.id)}
      organization={!task.personal}
    >
      <button
        type="button"
        title={t("taskPages.assign.change")}
        className="-mx-2 flex h-8 min-w-0 items-center gap-1 rounded-md px-2 outline-none hover:bg-muted focus-visible:ring-2 focus-visible:ring-ring"
      >
        <Who person={task.assignee} />
        <ChevronDownIcon
          aria-hidden
          className="size-4 shrink-0 text-muted-foreground"
        />
      </button>
    </Pick>
  );
}

// "Give it to my bot", which names one of the reader's own.
function Give({ port, give }: { port: TaskPort; give: (bot: string) => void }) {
  const { t } = useEnv();
  return (
    <Pick
      load={() => port.myBots()}
      none={t("taskPages.give.none")}
      choose={(bot) => give(bot.id)}
      organization
    >
      <Button variant="outline" className="h-9 rounded-row px-3 text-sm">
        {t("taskPages.give")}
      </Button>
    </Pick>
  );
}

// A menu of people or bots, read as it opens.
function Pick({
  load,
  none,
  choose,
  organization,
  children,
}: {
  load: () => Promise<readonly Sender[]>;
  none: string;
  choose: (one: Sender) => void;
  // The list is an organization's.
  organization?: boolean;
  children: ReactNode;
}) {
  const { t, why, leftOut } = useEnv();
  const [read, setRead] = useState<{
    all?: readonly Sender[];
    failed?: unknown;
  }>({});
  return (
    <DropdownMenu
      onOpenChange={(open) => {
        if (!open) return;
        setRead({});
        load().then(
          (all) => setRead({ all }),
          (failed: unknown) => setRead({ failed }),
        );
      }}
    >
      <DropdownMenuTrigger asChild>{children}</DropdownMenuTrigger>
      <DropdownMenuContent align="start" className="min-w-48">
        {read.all?.map((one) => (
          <DropdownMenuItem key={one.id} onSelect={() => choose(one)}>
            <Face sender={one} size={24} />
            {one.name}
          </DropdownMenuItem>
        ))}
        {!read.all && (
          <p role="status" className="px-2 py-1 text-sm text-muted-foreground">
            {read.failed ? why(read.failed) : t("taskPages.loading")}
          </p>
        )}
        {read.all?.length === 0 && none && (
          <p className="px-2 py-1 text-sm text-muted-foreground">{none}</p>
        )}
        {read.all && organization && leftOut && (
          <p className="max-w-64 px-2 py-1 text-xs text-muted-foreground">
            {leftOut}
          </p>
        )}
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

// One question, with its buttons and a line while it is the reader's to
// answer.
function Asked({
  question,
  answer,
  withdraw,
  busy,
  changed,
}: {
  question: Question;
  answer: (answer: { button?: number; words?: string }) => Promise<void>;
  withdraw: () => void;
  busy: boolean;
  changed: () => void;
}) {
  const { t, when, why } = useEnv();
  const [asking, setAsking] = useState(false);
  const { withdrawal } = question;
  return (
    <div className="mt-6 rounded-xl border px-4 pt-4 pb-5">
      <p className="mb-2 flex items-center gap-2 text-sm">
        <Face sender={question.by} size={24} />
        <span className="min-w-0 truncate font-title">{question.by.name}</span>
        <time className="ml-auto text-xs text-muted-foreground">
          {when(question.at)}
        </time>
      </p>
      <p className="mb-3 text-read whitespace-pre-wrap wrap-anywhere">
        <Mentions text={question.text} />
      </p>
      {question.outside && (
        <p className="-mt-2 mb-3 text-sm text-muted-foreground">
          {t("taskPages.outside")}
        </p>
      )}
      {question.outcome ? (
        <Ended
          outcome={question.outcome}
          takenBack={t("taskPages.answer.takenBack")}
          when={when}
        />
      ) : (
        question.yours && (
          <Answers
            low
            about={question.id}
            buttons={question.buttons.map((button, place) => ({
              ...button,
              press: () => answer({ button: place }),
            }))}
            line={{
              label: t("taskPages.answer.other"),
              send: (words) => answer({ words }),
            }}
            why={why}
            sent={changed}
          />
        )
      )}
      {withdrawal && (
        <>
          <Button
            variant="outline"
            className="h-9 rounded-row px-3 text-sm"
            disabled={busy}
            onClick={() => setAsking(true)}
          >
            {t("taskPages.withdraw")}
          </Button>
          <Confirm
            open={asking}
            close={() => setAsking(false)}
            title={t("taskPages.withdraw.ask")}
            about={`${t("taskPages.withdraw.about", {
              name: called(t, withdrawal.answerer, "topic"),
            })}\n${t(
              withdrawal.resumes
                ? "taskPages.withdraw.resumes"
                : "taskPages.withdraw.stays",
            )}`}
            no={t("taskPages.cancel")}
            yes={t("taskPages.withdraw.yes")}
            run={withdraw}
          />
        </>
      )}
    </div>
  );
}

function Heading({
  name,
  count,
  action,
}: {
  name: string;
  count: number;
  action?: ReactNode;
}) {
  return (
    <div className="mt-5 mb-2 flex min-h-8 items-center gap-2">
      <h2 className="text-name font-semibold">{name}</h2>
      {count > 0 && (
        <span className="text-sm text-muted-foreground">{count}</span>
      )}
      <span className="ml-auto">{action}</span>
    </div>
  );
}

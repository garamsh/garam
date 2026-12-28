import { CheckIcon, ChevronRightIcon, RotateCcwIcon } from "lucide-react";
import { type ReactNode, useCallback, useState } from "react";

import { Answers, Ended } from "../arrivals/answers";
import { Documents } from "../arrivals/documents";
import { Face } from "../arrivals/face";
import { Mentions, Said } from "../arrivals/said";
import { EmptyPane } from "../components/empty-pane";
import { Rows } from "../components/rows-loading";
import { useRead } from "../skills/env";
import { Button } from "../ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "../ui/dropdown-menu";
import { Input } from "../ui/input";
import { TaskMenu } from "./actions";
import { useEnv } from "./env";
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
  move,
  remove,
  back,
  changed,
}: {
  port: TaskPort;
  id: string;
  // Changes when the task is to be read again.
  stamp: number;
  busy: boolean;
  // Runs one change of this task, saying a failure.
  act: (call: () => Promise<void>) => void;
  move: (task: TaskDetail, to: MoveKind, assignee?: string) => void;
  remove: (task: TaskDetail) => void;
  back: () => void;
  changed: () => void;
}) {
  const env = useEnv();
  const { t, why, when } = env;
  const load = useCallback(() => port.get(id), [port, id]);
  const read = useRead(load, stamp);
  const task = read.data;
  const title = task ? task.title || t("taskPages.untitled") : "";
  return (
    <div className="flex min-h-0 min-w-0 flex-1 flex-col">
      <header className="flex h-13 shrink-0 items-center gap-2 pr-6 pl-10 text-sm">
        <nav
          aria-label={t("taskPages.crumbs")}
          className="flex min-w-0 flex-1 items-center gap-2"
        >
          <button
            type="button"
            onClick={back}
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
        {task && (
          <>
            {task.givable && <Give port={port} task={task} act={act} />}
            {(["finish", "reopen"] as const)
              .filter((kind) => task.moves.includes(kind))
              .map((kind) => (
                <Button
                  key={kind}
                  variant="outline"
                  className="h-9 rounded-row px-3 text-sm"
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
            />
          </>
        )}
      </header>
      <div className="min-h-0 flex-1 overflow-y-auto px-8 pb-10">
        <div className="mx-auto flex w-full max-w-200 flex-col pt-7">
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
              <h1 className="mb-4 text-2xl leading-10 font-title wrap-anywhere">
                {title}
              </h1>
              <dl className="grid grid-cols-[96px_minmax(0,1fr)] border-b pb-4 text-sm">
                <Property name={t("taskPages.column.stage")}>
                  <StageMark stage={task.stage} />
                </Property>
                <Property name={t("taskPages.column.assignee")}>
                  <Assignee port={port} task={task} move={move} />
                </Property>
                <Property name={t("taskPages.column.requester")}>
                  <Who person={task.requestedBy} />
                </Property>
                {task.due && (
                  <Property name={t("taskPages.column.due")}>
                    {env.due(task.due)}
                  </Property>
                )}
              </dl>
              {task.unreadable ? (
                <p className="pt-4 text-sm text-muted-foreground">
                  {t("taskPages.unreadable")}
                </p>
              ) : (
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
                  changed={changed}
                />
              ))}
              <Documents
                of={`${task.id} ${task.links.join(" ")}`}
                load={() => port.documents(task)}
                open={env.openLink}
                why={why}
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
              <Heading
                name={t("taskPages.comments")}
                count={task.comments.length}
              />
              {task.comments.map((comment) => (
                <Said
                  key={comment.id}
                  from={comment.by}
                  time={when(comment.at)}
                  text={comment.body}
                />
              ))}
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

function Property({ name, children }: { name: string; children: ReactNode }) {
  return (
    <>
      <dt className="flex min-h-9 items-center text-muted-foreground">
        {name}
      </dt>
      <dd className="flex min-h-9 min-w-0 items-center">{children}</dd>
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
  if (!task.moves.includes("assign")) return <Who person={task.assignee} />;
  return (
    <Pick
      load={() => port.people()}
      none=""
      choose={(person) => move(task, "assign", person.id)}
    >
      <button
        type="button"
        className="-mx-2 flex h-8 min-w-0 items-center rounded-md px-2 outline-none hover:bg-muted focus-visible:ring-2 focus-visible:ring-ring"
      >
        <Who person={task.assignee} />
      </button>
    </Pick>
  );
}

// "Give it to my bot", which names one of the reader's own.
function Give({
  port,
  task,
  act,
}: {
  port: TaskPort;
  task: TaskDetail;
  act: (call: () => Promise<void>) => void;
}) {
  const { t } = useEnv();
  return (
    <Pick
      load={() => port.myBots()}
      none={t("taskPages.give.none")}
      choose={(bot) => act(() => port.give(task, bot.id))}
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
  children,
}: {
  load: () => Promise<readonly Sender[]>;
  none: string;
  choose: (one: Sender) => void;
  children: ReactNode;
}) {
  const { t, why } = useEnv();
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
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

// One question, with its buttons and a line while it is the reader's to
// answer.
function Asked({
  question,
  answer,
  changed,
}: {
  question: Question;
  answer: (answer: { button?: number; words?: string }) => Promise<void>;
  changed: () => void;
}) {
  const { t, when, why } = useEnv();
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

// One line, sent by Enter. What did not go stays in the box.
function CommentBox({
  send,
  sent,
}: {
  send: (body: string) => Promise<void>;
  sent: () => void;
}) {
  const { t, why } = useEnv();
  const [body, setBody] = useState("");
  const [sending, setSending] = useState(false);
  const [failed, setFailed] = useState<string>();
  const submit = async () => {
    const said = body.trim();
    if (!said || sending) return;
    setSending(true);
    setFailed(undefined);
    try {
      await send(said);
      setBody("");
      sent();
    } catch (error) {
      setFailed(why(error));
    } finally {
      setSending(false);
    }
  };
  return (
    <>
      <Input
        aria-label={t("taskPages.comment")}
        placeholder={t("taskPages.comment")}
        value={body}
        readOnly={sending}
        aria-busy={sending}
        className="mt-2 h-11 shrink-0 rounded-row px-3 text-sm read-only:opacity-50 dark:bg-transparent"
        onChange={(event) => setBody(event.target.value)}
        onKeyDown={(event) => {
          if (event.key === "Enter" && !event.nativeEvent.isComposing)
            void submit();
        }}
      />
      {failed && (
        <p role="alert" className="mt-2 text-sm text-danger">
          {failed}
        </p>
      )}
    </>
  );
}

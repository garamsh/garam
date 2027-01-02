import { useCallback, useEffect, useRef, useState } from "react";

import { EmptyPane } from "../components/empty-pane";
import { Rows } from "../components/rows-loading";
import { ScreenHead } from "../components/screen-head";
import { useRetryAfter } from "../hooks/use-retry-after";
import { OrgUnread } from "../inbox/org-filter";
import { useRead } from "../skills/env";
import { cn } from "../lib/class-names";
import { Button } from "../ui/button";
import { TaskPage } from "./detail";
import { useEnv } from "./env";
import { TaskTable } from "./list";
import { TaskOverview } from "./overview";
import type { MoveKind, TaskSummary, Unshared } from "./model";
import { NewTask } from "./new-task";
import type { TaskPort } from "./port";
import { NO_NARROW } from "./rows";
import { ReturnWindow } from "./return-window";
import { useShare } from "./share";

const UNREAD = {
  failed: "taskPages.orgFailed",
  old: "taskPages.orgOld",
  moving: "taskPages.orgMoving",
} as const;

/**
 * The tasks of one organization (ADR-0475): the list, one task's own
 * page, and the window a new one is written in. The app says which task
 * is open, as its router has it.
 */
export function TasksScreen({
  port,
  task,
  choose,
  board,
  write,
  written,
}: {
  port: TaskPort;
  task?: string;
  choose: (id: string | undefined) => void;
  // The list as the tab of a screen that has its own name and head:
  // grouped by how each task stands.
  board?: boolean;
  // Asks for the window a new task is written in; `written` hears that
  // it closed.
  write?: boolean;
  written?: () => void;
}) {
  const { t, why, menu } = useEnv();
  const [stamp, setStamp] = useState(0);
  const changed = useCallback(() => setStamp((n) => n + 1), []);
  useEffect(() => port.subscribe?.(changed), [port, changed]);
  const load = useCallback(() => port.list(), [port]);
  const read = useRead(load, stamp);
  useRetryAfter(read.data?.unread, changed);
  const [writing, setWriting] = useState(false);
  const [returning, setReturning] = useState<TaskSummary>();
  const [busy, setBusy] = useState<ReadonlySet<string>>(new Set());
  const [failed, setFailed] = useState<{ error: unknown }>();
  const [narrow, setNarrow] = useState(NO_NARROW);
  const page = useRef<HTMLDivElement>(null);
  const list = useRef<HTMLDivElement>(null);
  const last = useRef<string>(undefined);
  const share = useShare((one, link) => port.share(one, link));
  // The focus goes to the page that opens, so its keys work at once, and
  // back to the task's line when it closes.
  useEffect(() => {
    if (task) page.current?.focus();
    else if (last.current)
      [...(list.current?.querySelectorAll<HTMLElement>("[data-row]") ?? [])]
        .find((line) => line.dataset.row === last.current)
        ?.focus();
    last.current = task;
  }, [task]);

  // One change of one task: it shows as on its way at once, and what is
  // drawn after it is what garam then says.
  const act = (id: string, call: () => Promise<void>, after?: () => void) => {
    setFailed(undefined);
    setBusy((was) => new Set(was).add(id));
    void call()
      .then(after, (error: unknown) => setFailed({ error }))
      .finally(() => {
        setBusy((was) => {
          const left = new Set(was);
          left.delete(id);
          return left;
        });
        changed();
      });
  };
  // A task given asks about the pages its assignee cannot read.
  const giving = (id: string, call: () => Promise<readonly Unshared[]>) =>
    act(id, () => call().then((pages) => share.ask(id, pages)));
  const move = (one: TaskSummary, to: MoveKind, assignee?: string) => {
    // A task is handed back with why, which is written first.
    if (to === "return") setReturning(one);
    else giving(one.id, () => port.move(one, to, assignee));
  };
  const handBack = async (one: TaskSummary, note: string) => {
    const pages = await port.move(one, "return", undefined, note);
    share.ask(one.id, pages);
    changed();
  };
  const remove = (one: TaskSummary) =>
    act(
      one.id,
      () => port.remove(one),
      () => {
        if (task === one.id) choose(undefined);
      },
    );
  const refused = failed && (
    <p role="alert" className="py-2 text-sm text-danger">
      {why(failed.error)}
    </p>
  );

  const List = board ? TaskOverview : TaskTable;
  const tasks = read.data?.tasks;
  const none = tasks?.length === 0;
  // Part was not read: what is not here may yet exist.
  const partial =
    !!read.failure || !!read.data?.unread.length || !!read.data?.more;
  const listed = (
    // Kept while a task is open, so its tab, filters and page stay.
    <div
      ref={list}
      hidden={!!task}
      className={cn(
        "flex min-h-0 min-w-0 flex-1 flex-col overflow-y-auto px-10 pt-7 max-md:px-4 max-md:pt-0",
        task && "hidden",
      )}
    >
      <NewTask
        port={port}
        open={writing || !!write}
        personal={narrow.kind === "personal"}
        close={() => {
          setWriting(false);
          written?.();
        }}
        made={(id, unshared) => {
          share.ask(id, unshared);
          changed();
        }}
      />
      {!board && (
        <ScreenHead title={t("taskPages.title")} lead={menu}>
          {!none && (
            <Button
              className="h-9 rounded-row px-3 text-sm font-semibold"
              onClick={() => setWriting(true)}
            >
              {t("taskPages.new")}
            </Button>
          )}
        </ScreenHead>
      )}
      <div
        className={cn(
          "mt-2 flex flex-1 flex-col pb-6",
          board && "mx-auto mt-0 w-full max-w-200",
        )}
      >
        {read.data?.unread.map((one) => (
          <OrgUnread
            key={one.id}
            line={t(UNREAD[one.why], { name: one.name })}
            retry={t("taskPages.retry")}
            onRetry={read.reload}
          />
        ))}
        {!!read.failure && tasks && (
          <OrgUnread
            line={why(read.failure)}
            retry={t("taskPages.retry")}
            onRetry={read.reload}
          />
        )}
        {refused}
        {!tasks && !read.failure && (
          <Rows label={t("taskPages.loading")} rows={6} />
        )}
        {!tasks && !!read.failure && (
          <EmptyPane
            line={t("taskPages.failed")}
            about={why(read.failure)}
            action={{ label: t("taskPages.retry"), run: read.reload }}
          />
        )}
        {none && !partial && (
          <div className="flex flex-1 flex-col items-center justify-center gap-4 pb-16">
            <p className="text-lg font-semibold">{t("taskPages.empty")}</p>
            <Button
              className="h-9 rounded-row px-3 text-sm"
              onClick={() => setWriting(true)}
            >
              {t("taskPages.new")}
            </Button>
          </div>
        )}
        {tasks && !none && (
          <List
            tasks={tasks}
            beside={port.beside}
            partial={partial}
            narrow={narrow}
            setNarrow={setNarrow}
            busy={busy}
            open={choose}
            move={move}
            remove={remove}
          />
        )}
        {read.data?.more && (
          <p className="px-3 py-3 text-sm text-muted-foreground">
            {t("taskPages.moreTasks")}
          </p>
        )}
      </div>
    </div>
  );
  return (
    <>
      {listed}
      {share.question}
      <ReturnWindow
        task={returning}
        send={handBack}
        close={() => setReturning(undefined)}
      />
      {task && (
        <div
          ref={page}
          tabIndex={-1}
          className="flex min-h-0 min-w-0 flex-1 flex-col focus-visible:ring-0"
          onKeyDown={(event) => {
            // Escape goes back to the list, but not out of a box being
            // written in.
            if (
              event.key === "Escape" &&
              !event.defaultPrevented &&
              !(event.target as Element).closest("input, textarea")
            )
              choose(undefined);
          }}
        >
          {refused && <div className="px-10">{refused}</div>}
          <TaskPage
            key={task}
            port={port}
            id={task}
            stamp={stamp}
            busy={busy.has(task)}
            act={(call) => act(task, call)}
            give={(one, bot) => giving(one.id, () => port.give(one, bot))}
            move={move}
            remove={remove}
            back={() => choose(undefined)}
            changed={changed}
          />
        </div>
      )}
    </>
  );
}

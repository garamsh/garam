import { type RefObject, useCallback, useEffect, useState } from "react";

import { Face } from "../arrivals/face";
import { Mentions, Said } from "../arrivals/said";
import { OrgBadge } from "../components/inbox";
import { Bar } from "../components/rows-loading";
import { orgColor } from "../lib/org-color";
import { useRead } from "../skills/env";
import { CommentBox } from "../task-pages/comment-box";
import { useEnv } from "../task-pages/env";
import { Button } from "../ui/button";
import { Beside } from "./beside";
import type { PageTaskPort } from "./port";

/**
 * One task of a page, beside its line: who has it and how it stands,
 * its words, what was said last and a box to answer in.
 */
export function TaskCard({
  port,
  task,
  at,
  close,
  openTask,
}: {
  port: PageTaskPort;
  // The task shown, or none while the card is closed.
  task: string | undefined;
  at: RefObject<Element | null>;
  close: () => void;
  // Goes to the task's own page.
  openTask: (task: string) => void;
}) {
  const { t } = useEnv();
  return (
    <Beside
      at={at}
      open={!!task}
      close={close}
      name={t("taskPages.column.title")}
    >
      {task && <Body key={task} port={port} id={task} openTask={openTask} />}
    </Beside>
  );
}

function Body({
  port,
  id,
  openTask,
}: {
  port: PageTaskPort;
  id: string;
  openTask: (task: string) => void;
}) {
  const { t, when, why } = useEnv();
  const [stamp, setStamp] = useState(0);
  const changed = useCallback(() => setStamp((n) => n + 1), []);
  useEffect(() => port.subscribe?.(changed), [port, changed]);
  const load = useCallback(() => port.get(id), [port, id]);
  const read = useRead(load, stamp);
  const task = read.data;

  if (!task)
    return read.failure ? (
      <div role="alert" className="flex items-center gap-2 text-sm">
        <span className="text-muted-foreground">{why(read.failure)}</span>
        <Button variant="ghost" size="sm" onClick={read.reload}>
          {t("taskPages.retry")}
        </Button>
      </div>
    ) : (
      <div role="status" aria-busy>
        <span className="sr-only">{t("taskPages.loading")}</span>
        <Bar className="h-4 w-2/5" />
        <Bar className="mt-3 h-4 w-4/5" />
      </div>
    );
  const last = task.comments.at(-1);
  return (
    <>
      <div className="flex items-center gap-3">
        <Face sender={task.assignee} />
        <div className="min-w-0 flex-1">
          <p className="flex items-baseline gap-2">
            <span className="truncate text-name font-title">
              {task.assignee.name}
            </span>
            <time className="shrink-0 text-xs text-muted-foreground">
              {when(task.changed)}
            </time>
          </p>
          {task.space && (
            <OrgBadge
              name={task.space.name}
              initial={task.space.own ? t("taskPages.ownSpace") : undefined}
              tint={task.space.own ? undefined : orgColor(task.space.id)}
            />
          )}
        </div>
        <Button
          variant="outline"
          className="h-9 self-start rounded-row px-4 text-sm font-choice"
          onClick={() => openTask(task.id)}
        >
          {t("taskPages.openTask")}
        </Button>
      </div>
      <h2 className="mt-3 text-lg font-title wrap-anywhere">{task.title}</h2>
      {task.unreadable ? (
        <p className="mt-1 text-sm text-muted-foreground">
          {t("taskPages.unreadable")}
        </p>
      ) : (
        task.text && (
          <p className="mt-1 text-name whitespace-pre-wrap wrap-anywhere">
            <Mentions text={task.text} />
          </p>
        )
      )}
      {last && (
        <div className="mt-1">
          <Said from={last.by} time={when(last.at)} text={last.body} />
        </div>
      )}
      <CommentBox send={(body) => port.comment(task, body)} sent={changed} />
    </>
  );
}

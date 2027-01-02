import { useCallback, useEffect, useState } from "react";

import { Rows } from "../components/rows-loading";
import { useRead } from "../skills/env";
import { Button } from "../ui/button";
import { useEnv } from "./env";
import type { TaskPort } from "./port";
import { sorted } from "./rows";
import { TaskRow } from "./task-row";

/**
 * The open tasks a bot is responsible for or helps with, as its own
 * page lists them. `onGive` opens what gives it one; without it there
 * is no such button.
 */
export function BotTasks({
  port,
  bot,
  onOpen,
  onGive,
}: {
  port: TaskPort;
  bot: { grn: string; name: string };
  onOpen: (task: string) => void;
  onGive?: () => void;
}) {
  const { t, why } = useEnv();
  const [stamp, setStamp] = useState(0);
  const changed = useCallback(() => setStamp((n) => n + 1), []);
  useEffect(() => port.subscribe?.(changed), [port, changed]);
  const load = useCallback(() => port.list(), [port]);
  const read = useRead(load, stamp);
  const tasks =
    read.data &&
    sorted(
      read.data.tasks.filter(
        (task) =>
          task.stage !== "done" &&
          [task.assignee, ...(task.helpers ?? [])].some(
            (one) => one.id === bot.grn,
          ),
      ),
      { by: "stage", down: false },
    );
  // Part was not read: what is not here may yet exist.
  const partial =
    !!read.failure || !!read.data?.unread.length || !!read.data?.more;
  return (
    <section aria-label={t("taskPages.title")} className="@container">
      <div className="flex min-h-9 items-center gap-2">
        <h2 className="text-name font-bold">{t("taskPages.title")}</h2>
        {tasks && !partial && (
          <span className="text-sm text-muted-foreground tabular-nums">
            {tasks.length}
          </span>
        )}
        {onGive && (
          <Button
            variant="secondary"
            className="ml-auto h-8 rounded-row px-3 text-sm font-semibold"
            onClick={onGive}
          >
            {t("taskPages.assignTo")}
          </Button>
        )}
      </div>
      {partial && (read.failure || read.data?.unread.length) ? (
        <div role="alert" className="flex items-center gap-2 text-sm">
          <span className="text-muted-foreground">
            {read.failure ? why(read.failure) : t("taskPages.failed")}
          </span>
          <Button variant="ghost" size="sm" onClick={read.reload}>
            {t("taskPages.retry")}
          </Button>
        </div>
      ) : null}
      {!tasks && !read.failure && (
        <Rows label={t("taskPages.loading")} rows={2} />
      )}
      {tasks?.length === 0 && !partial && (
        <p role="note" className="py-2 text-sm text-muted-foreground">
          {t("taskPages.empty")}
        </p>
      )}
      <ul className="-mx-3">
        {tasks?.map((task) => (
          <li key={task.id}>
            <TaskRow task={task} open={onOpen} />
          </li>
        ))}
      </ul>
    </section>
  );
}

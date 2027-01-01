import { useCallback } from "react";

import { useEnv } from "../task-pages/env";
import { Button } from "../ui/button";
import { PageTaskLine } from "./line";
import type { PageTaskPort } from "./port";
import { useTasksRead } from "./read";

/**
 * The tasks of a page, a line each. Nothing is drawn where the page has
 * none.
 */
export function PageTasks({
  port,
  page,
  openTask,
}: {
  port: PageTaskPort;
  page: string;
  openTask: (task: string) => void;
}) {
  const { t, why } = useEnv();
  const load = useCallback(() => port.ofPage(page), [port, page]);
  const read = useTasksRead(port.subscribe, load);

  if (!read.data)
    return read.failure ? (
      <div role="alert" className="flex items-center gap-2 text-sm">
        <span className="text-muted-foreground">{why(read.failure)}</span>
        <Button variant="ghost" size="sm" onClick={read.reload}>
          {t("taskPages.retry")}
        </Button>
      </div>
    ) : null;
  if (read.data.length === 0) return null;
  return (
    <section aria-label={t("taskPages.ofPage")}>
      <h2 className="mb-1.5 text-xs font-semibold text-muted-foreground">
        {t("taskPages.ofPage")}
      </h2>
      <ul>
        {read.data.map((task) => (
          <li key={task.id}>
            <PageTaskLine task={task} openTask={openTask} />
          </li>
        ))}
      </ul>
    </section>
  );
}

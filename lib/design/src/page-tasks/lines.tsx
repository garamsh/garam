import { useCallback, useEffect, useRef, useState } from "react";

import { Face } from "../arrivals/face";
import { StageGlyph } from "../inbox/stage-glyph";
import { useRead } from "../skills/env";
import { useEnv } from "../task-pages/env";
import { Button } from "../ui/button";
import { TaskCard } from "./card";
import type { PageTaskPort } from "./port";

/**
 * The tasks of a page: a line each, of the stage, the title, the state
 * and who has it. Pressed, a line opens its task beside it. Nothing is
 * drawn where the page has none.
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
  const [stamp, setStamp] = useState(0);
  const changed = useCallback(() => setStamp((n) => n + 1), []);
  useEffect(() => port.subscribe?.(changed), [port, changed]);
  const load = useCallback(() => port.ofPage(page), [port, page]);
  const read = useRead(load, stamp);
  const [open, setOpen] = useState<string>();
  const at = useRef<HTMLElement | null>(null);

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
            <button
              type="button"
              data-share-at={task.id}
              aria-haspopup="dialog"
              aria-expanded={open === task.id}
              // The icon stands under the heading's first letter; only the
              // ground of the line reaches outside.
              className="-mx-3 flex h-10 w-[calc(100%+1.5rem)] items-center rounded-row px-3 text-left text-name outline-none hover:bg-muted focus-visible:ring-3 focus-visible:ring-ring/50 aria-expanded:bg-muted data-asked:bg-muted touch:h-11"
              onClick={(event) => {
                at.current = event.currentTarget;
                setOpen(open === task.id ? undefined : task.id);
              }}
            >
              <StageGlyph stage={task.stage} />
              <span className="ml-3 min-w-0 flex-1 truncate pr-3">
                {task.title}
              </span>
              <span className="w-16 shrink-0 truncate text-xs text-muted-foreground">
                {t(`taskPages.stage.${task.stage}`)}
              </span>
              <span className="flex w-21 shrink-0 items-center gap-2 text-xs text-muted-foreground">
                <Face sender={task.assignee} size={24} />
                <span className="truncate">{task.assignee.name}</span>
              </span>
            </button>
          </li>
        ))}
      </ul>
      <TaskCard
        port={port}
        task={open}
        at={at}
        close={() => setOpen(undefined)}
        openTask={openTask}
      />
    </section>
  );
}

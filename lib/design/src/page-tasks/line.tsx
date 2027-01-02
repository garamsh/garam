import { Face } from "../arrivals/face";
import { StageGlyph } from "../inbox/stage-glyph";
import { useEnv } from "../task-pages/env";
import { CheckLine } from "./line-of";
import type { useNamedTasks } from "./named";
import type { TaskSummary } from "../task-pages/model";

const LINE =
  // The icon stands under the heading's first letter; only the ground of
  // the line reaches outside.
  "-mx-3 flex h-10 w-[calc(100%+1.5rem)] items-center rounded-row px-3 text-left text-name touch:h-11";

/**
 * A task where a page names it: its stage, title, state and who has it.
 * Pressed, it opens the task's screen.
 */
export function PageTaskLine({
  task,
  openTask,
}: {
  task: TaskSummary;
  openTask: (task: string) => void;
}) {
  const { t } = useEnv();
  return (
    <button
      type="button"
      data-share-at={task.id}
      data-task-line
      className={`${LINE} outline-none hover:bg-muted focus-visible:ring-3 focus-visible:ring-ring/50 data-asked:bg-muted`}
      onClick={() => openTask(task.id)}
    >
      <StageGlyph stage={task.stage} />
      <span className="ml-3 min-w-0 flex-1 truncate pr-3">{task.title}</span>
      <span className="w-20 shrink-0 truncate text-xs text-muted-foreground">
        {t(`taskPages.stage.${task.stage}`)}
      </span>
      <span className="flex w-21 shrink-0 items-center gap-2 text-xs text-muted-foreground">
        <Face sender={task.assignee} size={24} />
        <span className="truncate">{task.assignee.name}</span>
      </span>
    </button>
  );
}

// A line whose task the reader may not read, or that is there no longer.
export function UnreadableTaskLine() {
  const { t } = useEnv();
  return (
    <p className={`${LINE} text-muted-foreground`}>
      <span className="truncate">{t("taskPages.unreadableTask")}</span>
    </p>
  );
}

/**
 * The line of the task a body names by ID, as far as it was read.
 */
export function NamedTaskLine({
  id,
  read,
  openTask,
}: {
  id: string;
  read: ReturnType<typeof useNamedTasks>;
  openTask: (task: string) => void;
}) {
  const { why } = useEnv();
  const task = read.tasks?.get(id);
  // Where the page keeps lines, each is drawn as one of them.
  if (read.lines) {
    if (task) return <CheckLine task={task} openTask={openTask} />;
    const line = read.lines.get(id);
    if (line && read.tasks) return <CheckLine task={line} />;
  }
  if (task) return <PageTaskLine task={task} openTask={openTask} />;
  if (read.tasks) return <UnreadableTaskLine />;
  return (
    <p className={`${LINE} text-muted-foreground`}>
      <span className="truncate">{read.failure ? why(read.failure) : ""}</span>
    </p>
  );
}

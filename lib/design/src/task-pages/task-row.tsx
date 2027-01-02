import { FileTextIcon, MessageCircleIcon } from "lucide-react";

import { Face } from "../arrivals/face";
import { particles } from "../cowork/errand/josa";
import { StageGlyph } from "../inbox/stage-glyph";
import { cn } from "../lib/class-names";
import { useEnv } from "./env";
import type { TaskSource, TaskSummary } from "./model";
import { holders as of } from "./rows";
import { started } from "./stage";

/**
 * A task as a line of a list: how it stands, its title, where it came
 * from, who has it and the day it is due. The one responsible comes
 * first. The line is as narrow as its holder, which drops where it came
 * from first.
 */
export function TaskRow({
  task,
  open,
  badge,
  className,
}: {
  className?: string;
  task: TaskSummary;
  open: (id: string) => void;
  // A word beside the title, such as that the task is the reader's own.
  badge?: string;
}) {
  const env = useEnv();
  const { t, due } = env;
  const holders = of(task);
  const start = started(task.stage, task.start, env);
  const names = holders
    .map((one) => (one.you ? t("taskPages.you") : one.name))
    .join(", ");
  return (
    <button
      type="button"
      data-row={task.id}
      data-share-at={task.id}
      onClick={() => open(task.id)}
      className={cn(
        "flex min-h-11 w-full min-w-0 cursor-pointer items-center gap-3 rounded-row px-3 text-left outline-none hover:bg-muted focus-visible:ring-3 focus-visible:ring-ring/50 data-asked:bg-muted",
        className,
      )}
    >
      <StageGlyph stage={start?.ring ?? task.stage} />
      <span className="sr-only">{t(`taskPages.stage.${task.stage}`)}</span>
      <span className="flex min-w-0 flex-1 items-center gap-2">
        <span className="truncate text-name font-medium">
          {task.title || t("taskPages.untitled")}
        </span>
        {badge && (
          <span className="shrink-0 rounded-md bg-muted px-2 text-caption leading-5 font-medium text-muted-foreground">
            {badge}
          </span>
        )}
        {start && (
          <span className="truncate text-sm text-muted-foreground">
            {start.words}
          </span>
        )}
      </span>
      <span className="hidden w-45 shrink-0 items-center gap-2 text-sm text-muted-foreground @2xl:flex">
        {task.source && <Source source={task.source} />}
      </span>
      <span className="flex w-33 shrink-0 items-center gap-2 text-sm text-muted-foreground">
        <span className="flex shrink-0 -space-x-1.5">
          {holders.slice(0, 3).map((one) => (
            <span key={one.id} className="rounded-full ring-2 ring-background">
              <Face sender={one} size={24} />
            </span>
          ))}
        </span>
        <span className="truncate">{names}</span>
      </span>
      <span className="w-18 shrink-0 truncate text-right text-sm text-muted-foreground">
        {task.due && due(task.due)}
      </span>
    </button>
  );
}

function Source({ source }: { source: TaskSource }) {
  const { t } = useEnv();
  const Icon = source.kind === "page" ? FileTextIcon : MessageCircleIcon;
  const words =
    source.kind === "page"
      ? source.title
      : source.with
        ? t("taskPages.source.chatWith", {
            name: source.with,
            wa: particles(source.with).wa,
          })
        : t("taskPages.source.chat");
  return (
    <>
      <Icon aria-hidden className="size-4 shrink-0" />
      <span className="truncate">{words}</span>
    </>
  );
}

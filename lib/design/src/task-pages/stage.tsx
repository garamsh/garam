import { StageGlyph } from "../inbox/stage-glyph";
import { cn } from "../lib/class-names";
import { type TaskPagesEnv, useEnv } from "./env";
import type { Stage, TaskStart } from "./model";

const MINUTE = 60_000;

// What a bot's start on the task says in place of its stage, with the
// ring that goes with it. Nothing where the stage says it all: the
// reader's own turn, a task done, and a state not known here.
export function started(
  stage: Stage,
  start: TaskStart | undefined,
  { t, language }: TaskPagesEnv,
): { ring: Stage; words: string } | undefined {
  if (!start || stage === "yours" || stage === "done") return undefined;
  if (start.state === "running") {
    const minutes = start.since
      ? Math.floor((Date.now() - Date.parse(start.since)) / MINUTE)
      : 0;
    const words =
      minutes > 0
        ? t("taskPages.start.workingFor", { minutes: String(minutes) })
        : t("taskPages.start.working");
    return { ring: "doing", words };
  }
  if (start.state !== "waiting") return undefined;
  const waiting = (words: string) => ({ ring: "waiting" as const, words });
  switch (start.reason) {
    case "starting":
      return waiting(t("taskPages.start.preparing"));
    case "turn":
      return waiting(t("taskPages.start.turn"));
    case "away":
      return waiting(t("taskPages.start.away"));
    case "limit": {
      if (!start.until) break;
      const time = new Intl.DateTimeFormat(language, {
        hour: "2-digit",
        minute: "2-digit",
        hourCycle: "h23",
      }).format(new Date(start.until));
      return waiting(t("taskPages.start.limit", { time }));
    }
  }
  return waiting(t("taskPages.start.waiting"));
}

// A task's stage in words beside its ring. The reader's turn stands out.
export function StageMark({
  stage,
  start,
}: {
  stage: Stage;
  start?: TaskStart;
}) {
  const env = useEnv();
  const said = started(stage, start, env);
  return (
    <span
      className={cn(
        "flex min-w-0 items-center gap-2 text-sm",
        stage === "yours" ? "font-semibold" : "text-muted-foreground",
      )}
    >
      <StageGlyph stage={said?.ring ?? stage} />
      <span className="truncate">
        {said?.words ?? env.t(`taskPages.stage.${stage}`)}
      </span>
    </span>
  );
}

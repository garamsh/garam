import { StageGlyph } from "../inbox/stage-glyph";
import { cn } from "../lib/class-names";
import { useEnv } from "./env";
import type { Stage } from "./model";

// A task's stage in words beside its ring. The reader's turn stands out.
export function StageMark({ stage }: { stage: Stage }) {
  const { t } = useEnv();
  return (
    <span
      className={cn(
        "flex min-w-0 items-center gap-2 text-sm",
        stage === "yours" ? "font-semibold" : "text-muted-foreground",
      )}
    >
      <StageGlyph stage={stage} />
      <span className="truncate">{t(`taskPages.stage.${stage}`)}</span>
    </span>
  );
}

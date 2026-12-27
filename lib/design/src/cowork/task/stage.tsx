import {
  CircleArrowRightIcon,
  CircleCheckIcon,
  CircleDotIcon,
  CirclePauseIcon,
  ContrastIcon,
  type LucideIcon,
} from "lucide-react";

import { cn } from "../../lib/class-names";
import type { Stage } from "../port/model";

const ICON: Record<Stage, LucideIcon> = {
  yours: CircleDotIcon,
  delivered: CircleArrowRightIcon,
  doing: ContrastIcon,
  waiting: CirclePauseIcon,
  done: CircleCheckIcon,
};

// A stage's icon. The person's own turn is the one drawn in colour, and
// the stage's word always stands beside it.
export function StageIcon({ stage }: { stage: Stage }) {
  const Icon = ICON[stage];
  return (
    <Icon
      aria-hidden
      className={cn(
        "size-3.75 shrink-0",
        stage === "yours" ? "text-warn" : "text-muted-foreground",
      )}
    />
  );
}

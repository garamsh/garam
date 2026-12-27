import type { ReactNode } from "react";

import type { Stage } from "../cowork/port/model";
import { cn } from "../lib/class-names";

// Each stage is a ring with what tells it apart inside.
const INSIDE: Record<Stage, ReactNode> = {
  yours: <circle cx="8" cy="8" r="2.4" fill="currentColor" stroke="none" />,
  delivered: <path d="M5 8h6m-2.4-2.4L11 8l-2.4 2.4" />,
  doing: (
    <path d="M8 4.4a3.6 3.6 0 0 1 0 7.2z" fill="currentColor" stroke="none" />
  ),
  waiting: <path d="M8 4.6V8l2.2 1.6" />,
  done: <path d="M5.2 8.2l2 2 3.6-4" />,
};

// A stage's glyph as the Inbox heads a group with it, heavier than the
// icon beside a task's own page. The person's own turn is in colour.
export function StageGlyph({ stage }: { stage: Stage }) {
  return (
    <svg
      aria-hidden
      data-stage={stage}
      viewBox="0 0 16 16"
      fill="none"
      stroke="currentColor"
      strokeWidth={1.6}
      strokeLinecap="round"
      strokeLinejoin="round"
      className={cn(
        "size-3.75 shrink-0",
        stage === "yours" ? "text-warn" : "text-muted-foreground",
      )}
    >
      <circle cx="8" cy="8" r="6.2" />
      {INSIDE[stage]}
    </svg>
  );
}

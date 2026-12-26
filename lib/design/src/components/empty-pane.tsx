import type { ReactNode } from "react";

import { Button } from "../ui/button";

// A screen, or the pane of one, with nothing in it (ADR-0430): one plain
// line in the middle and at most one outlined button.
export function EmptyPane({
  line,
  action,
  heading,
}: {
  line: ReactNode;
  action?: { label: string; run: () => void };
  // Whether the line is the screen's heading.
  heading?: boolean;
}) {
  const Line = heading ? "h1" : "p";
  return (
    <div className="flex min-h-[min(28rem,70vh)] flex-1 flex-col items-center justify-center gap-3 p-6 text-center">
      <Line className="text-sm font-normal text-muted-foreground">{line}</Line>
      {action && (
        <Button
          variant="outline"
          className="h-9 rounded-row px-4 font-choice"
          onClick={action.run}
        >
          {action.label}
        </Button>
      )}
    </div>
  );
}

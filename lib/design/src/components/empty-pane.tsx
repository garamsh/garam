import type { ReactNode } from "react";

import { Button } from "../ui/button";

// A screen, or the pane of one, with nothing in it (ADR-0430): one plain
// line in the middle and at most one outlined button.
export function EmptyPane({
  line,
  action,
  about,
  aside,
  heading,
}: {
  line: ReactNode;
  action?: { label: string; run: () => void };
  // What is said under the line.
  about?: ReactNode;
  // Another way on, quieter than the action and under it.
  aside?: { label: string; run: () => void };
  // Whether the line is the screen's heading.
  heading?: boolean;
}) {
  const Line = heading ? "h1" : "p";
  return (
    <div className="flex min-h-[min(28rem,70vh)] flex-1 flex-col items-center justify-center gap-3 p-6 text-center">
      <Line className="text-sm font-normal text-muted-foreground">{line}</Line>
      {about && <p className="text-sm text-muted-foreground">{about}</p>}
      {action && (
        <Button
          variant="outline"
          className="h-9 rounded-row px-4 font-choice"
          onClick={action.run}
        >
          {action.label}
        </Button>
      )}
      {aside && (
        <Button
          variant="ghost"
          className="h-8 rounded-row px-2.5 font-normal text-muted-foreground"
          onClick={aside.run}
        >
          {aside.label}
        </Button>
      )}
    </div>
  );
}

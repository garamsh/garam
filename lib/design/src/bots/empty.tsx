import type { ReactNode } from "react";

// The Bots screen with no bot: one line, and what makes one where the
// app can, in the middle of the room left.
export function BotsEmpty({
  line,
  action,
}: {
  line: string;
  action?: ReactNode;
}) {
  return (
    <div className="flex flex-1 flex-col items-center justify-center gap-3.5 text-center">
      <p className="text-sm text-muted-foreground">{line}</p>
      {action}
    </div>
  );
}

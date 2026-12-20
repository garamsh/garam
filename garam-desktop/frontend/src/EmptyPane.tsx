import type { LucideIcon } from "lucide-react";
import type { ReactNode } from "react";

// A screen, or the pane of one, with nothing in it (the UI review's
// choice S2·1): the section's own icon drawn large and soft in the
// middle, one line under it and at most one button. The line is the
// pane's heading where it has no other.
export function EmptyPane({
  icon: Icon,
  line,
  action,
  heading,
}: {
  icon: LucideIcon;
  line: ReactNode;
  action?: ReactNode;
  // Whether the line is the screen's heading.
  heading?: boolean;
}) {
  const Line = heading ? "h1" : "p";
  return (
    <div className="flex min-h-[min(28rem,70vh)] flex-1 flex-col items-center justify-center gap-3 p-7 text-center">
      <span
        aria-hidden
        className="mb-1 flex size-20 items-center justify-center rounded-[1.75rem] bg-gradient-to-b from-primary/10 to-muted text-primary/70"
      >
        <Icon className="size-9" strokeWidth={1.5} />
      </span>
      <Line className="text-base font-semibold">{line}</Line>
      {action}
    </div>
  );
}

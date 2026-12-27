import { cn } from "../lib/class-names";
import { Skeleton } from "../ui/skeleton";

// Bars of falling length, so a column of them reads as text.
const WIDTHS = ["w-3/4", "w-1/2", "w-2/3", "w-2/5"];

// A placeholder bar, tinted by the text's colour so it shows on the
// column's grey as on the page's white.
export function Bar({ className }: { className: string }) {
  return <Skeleton className={cn("bg-foreground/10", className)} />;
}

// Rows shaped like a list's, shown until the list is read, so the
// answer takes their place without the column jumping or flashing an
// empty line first. `label` is what a screen reader hears meanwhile.
export function Rows({
  label,
  rows = 3,
  avatar = true,
}: {
  label: string;
  rows?: number;
  avatar?: boolean;
}) {
  return (
    <div role="status" aria-busy className="flex flex-col gap-0.5">
      <span className="sr-only">{label}</span>
      {Array.from({ length: rows }, (_, row) => (
        // The rows are alike and never move, so their place keys them.
        <div key={row} className="flex min-h-8 items-center gap-2 px-2 py-1">
          {avatar && <Bar className="size-6 shrink-0 rounded-full" />}
          <Bar className={`h-3 ${WIDTHS[row % WIDTHS.length]}`} />
        </div>
      ))}
    </div>
  );
}

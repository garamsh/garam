import { cn } from "../lib/class-names";

// The mark of something unread. label says how much to a screen reader,
// which the dot alone does not.
function UnreadDot({
  label,
  className,
}: {
  label: string;
  className?: string;
}) {
  return (
    <>
      <span
        aria-hidden
        data-slot="unread-dot"
        className={cn("size-1.75 shrink-0 rounded-full bg-brand", className)}
      />
      <span className="sr-only">{label}</span>
    </>
  );
}

export { UnreadDot };

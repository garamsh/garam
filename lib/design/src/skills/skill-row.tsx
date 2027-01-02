import type { ReactNode } from "react";

// A skill in a list of them: the whole row opens it, and `end` says
// where it comes from or goes to.
export function SkillRow({
  icon,
  name,
  summary,
  mark,
  end,
  open,
  action,
}: {
  icon: ReactNode;
  name: string;
  summary: string;
  // A word beside the name.
  mark?: ReactNode;
  end?: ReactNode;
  // Absent where the row opens nothing.
  open?: () => void;
  // A control of its own, over the row's press area.
  action?: ReactNode;
}) {
  return (
    <li className="relative flex min-h-15 items-center gap-3.5 rounded-xl px-3 py-1.5 has-[button]:hover:bg-muted">
      <span
        aria-hidden
        className="shrink-0 text-muted-foreground [&>svg]:size-4.5"
      >
        {icon}
      </span>
      <span className="min-w-0 flex-1">
        <span className="flex items-baseline gap-2">
          {open ? (
            <button
              type="button"
              onClick={open}
              className="min-w-0 truncate text-left text-name font-semibold outline-none after:absolute after:inset-0 after:rounded-xl focus-visible:after:ring-2 focus-visible:after:ring-ring"
            >
              {name}
            </button>
          ) : (
            <span className="truncate text-name font-semibold">{name}</span>
          )}
          {mark && <span className="shrink-0 text-xs text-warn">{mark}</span>}
        </span>
        <span className="block truncate text-sm text-muted-foreground">
          {summary}
        </span>
      </span>
      {end && (
        <span className="max-w-2/5 shrink-0 truncate text-sm text-muted-foreground">
          {end}
        </span>
      )}
      {action && <span className="relative flex shrink-0">{action}</span>}
    </li>
  );
}

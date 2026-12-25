import { type ReactNode, useEffect, useRef } from "react";

import { cn } from "../lib/utils";

// The settings' one shape: a screen's name, and under it named boxes of
// rows. Every screen of the settings is drawn with these.
export function SettingsPage({
  title,
  count,
  action,
  children,
}: {
  title: string;
  // How many of what the screen lists there are.
  count?: number;
  action?: ReactNode;
  children: ReactNode;
}) {
  return (
    <section
      aria-label={title}
      className="mx-auto flex w-full max-w-220 flex-col gap-8"
    >
      <div className="flex min-h-9 items-center gap-3">
        <h1 className="screen-title">{title}</h1>
        {count !== undefined && (
          <span className="text-sm text-muted-foreground">{count}</span>
        )}
        {action && <div className="ml-auto flex gap-2">{action}</div>}
      </div>
      {children}
    </section>
  );
}

export function SettingsSection({
  title,
  action,
  children,
}: {
  title?: string;
  action?: ReactNode;
  children: ReactNode;
}) {
  return (
    <section aria-label={title} className="flex flex-col gap-3">
      {(title || action) && (
        <div className="flex min-h-8 items-center justify-between gap-3">
          <h2 className="text-name font-semibold">{title}</h2>
          {action}
        </div>
      )}
      {children}
    </section>
  );
}

// The box rows stand in, ruled apart short of its sides.
export function SettingsGroup({
  label,
  children,
}: {
  // What the box holds, where no heading over it says so.
  label?: string;
  children: ReactNode;
}) {
  return (
    <div
      role={label ? "group" : undefined}
      aria-label={label}
      className="overflow-hidden rounded-xl border bg-card [&>*+*]:before:absolute [&>*+*]:before:inset-x-4.5 [&>*+*]:before:top-0 [&>*+*]:before:h-px [&>*+*]:before:bg-border"
    >
      {children}
    </div>
  );
}

export function SettingsRow({
  id,
  leading,
  title,
  detail,
  wrap = false,
  children,
}: {
  // The name looking through the settings leads here by.
  id?: string;
  leading?: ReactNode;
  title: ReactNode;
  detail?: ReactNode;
  // The detail is read whole, over as many lines as it takes.
  wrap?: boolean;
  // What stands at the row's end: its control or its value.
  children?: ReactNode;
}) {
  return (
    <div
      data-slot="settings-row"
      data-setting={id}
      tabIndex={id ? -1 : undefined}
      className="relative flex min-h-16 flex-wrap items-center gap-x-3.5 gap-y-2 px-4.5 py-2.5 outline-none focus-visible:bg-accent"
    >
      {leading}
      <div className="min-w-0 flex-1 basis-40">
        <div className="flex items-center gap-2 text-sm font-semibold break-words">
          {title}
        </div>
        {detail && (
          <div
            className={cn(
              "mt-0.5 text-xs text-muted-foreground",
              wrap ? "break-words" : "truncate",
            )}
          >
            {detail}
          </div>
        )}
      </div>
      {children}
    </div>
  );
}

// What a read or a change failed with, beside the rows it is about.
export function SettingsFailure({ children }: { children: ReactNode }) {
  return (
    <p role="alert" className="text-xs text-danger">
      {children}
    </p>
  );
}

export function SettingsSwitch({
  label,
  checked,
  disabled,
  onChange,
}: {
  label: string;
  checked: boolean;
  disabled?: boolean;
  onChange: (checked: boolean) => void;
}) {
  return (
    <button
      type="button"
      role="switch"
      aria-label={label}
      aria-checked={checked}
      disabled={disabled}
      onClick={() => onChange(!checked)}
      className={cn(
        "relative h-5 w-9 shrink-0 rounded-full transition-colors outline-none after:absolute after:-inset-3 focus-visible:ring-3 focus-visible:ring-ring/50 disabled:opacity-50",
        checked ? "bg-primary" : "bg-input",
      )}
    >
      <span
        aria-hidden
        className={cn(
          "absolute top-0.5 left-0.5 size-4 rounded-full transition-transform motion-reduce:transition-none",
          checked ? "translate-x-4 bg-primary-foreground" : "bg-background",
        )}
      />
    </button>
  );
}

// Brings the row looked for into view and puts the focus on it, once it
// is drawn: a screen that is still reading draws it later.
export function useShownRow(row: string | undefined, shown: () => void) {
  const root = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const at = root.current;
    if (!row || !at) return;
    const find = () => {
      const one = at.querySelector<HTMLElement>(`[data-setting="${row}"]`);
      if (!one) return false;
      one.scrollIntoView({ block: "center" });
      one.focus();
      shown();
      return true;
    };
    if (find()) return;
    const watch = new MutationObserver(() => {
      if (find()) watch.disconnect();
    });
    watch.observe(at, { childList: true, subtree: true });
    return () => watch.disconnect();
  }, [row, shown]);
  return root;
}

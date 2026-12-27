import { type ComponentProps, type ReactNode, useEffect, useRef } from "react";

import { cn } from "../lib/class-names";
import { Button } from "../ui/button";

// The box of a filter or a search over a list: the border of the page's
// rules and no fill.
export const SETTINGS_FIELD =
  "border-border bg-transparent dark:border-border dark:bg-transparent dark:hover:bg-transparent";

// The button a row ends with.
export function SettingsButton({
  className,
  variant = "outline",
  ...props
}: ComponentProps<typeof Button>) {
  return (
    <Button
      variant={variant}
      className={cn("h-9 px-4 font-[550]", className)}
      {...props}
    />
  );
}

// Where looking through the settings arrives, shown for as long as the
// focus stays there.
export const SHOWN =
  "outline-none data-shown:bg-accent data-shown:ring-2 data-shown:ring-ring data-shown:ring-inset focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-inset";

// The settings' one shape: a screen's name, and under it named boxes of
// rows. Every screen of the settings is drawn with these.
export function SettingsPage({
  title,
  count,
  action,
  wide,
  children,
}: {
  title: string;
  // A screen laid out in columns takes more of the window.
  wide?: boolean;
  // How many of what the screen lists there are.
  count?: number;
  action?: ReactNode;
  children: ReactNode;
}) {
  return (
    <section
      aria-label={title}
      data-wide={wide || undefined}
      className={cn(
        "mx-auto flex w-full flex-col",
        wide ? "max-w-270 gap-6" : "max-w-220 gap-8",
      )}
    >
      <div className={cn("flex items-center gap-3", !wide && "min-h-11")}>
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
  id,
  title,
  count,
  action,
  menu,
  children,
}: {
  // The name looking through the settings leads here by.
  id?: string;
  title?: string;
  // How many the section holds, said faintly after its name.
  count?: number;
  action?: ReactNode;
  // A ⋯ of the section's own, in the column of its rows'.
  menu?: ReactNode;
  children: ReactNode;
}) {
  return (
    <section
      aria-label={title}
      data-setting={id}
      tabIndex={id ? -1 : undefined}
      className={cn("flex flex-col gap-3 rounded-xl", SHOWN)}
    >
      {(title || action || menu) && (
        <div className="flex min-h-8 items-center justify-between gap-3">
          <h2 className="text-name font-semibold">
            {title}
            {count !== undefined && (
              <span className="ml-2 text-sm font-normal text-muted-foreground">
                {count}
              </span>
            )}
          </h2>
          {menu ? (
            // A row ends 1px of border and its padding in from the box.
            <div className="mr-[calc(--spacing(4)+1px)] flex items-center gap-3">
              {action}
              {menu}
            </div>
          ) : (
            action
          )}
        </div>
      )}
      {children}
    </section>
  );
}

// The box rows stand in, ruled apart short of its sides.
export const SETTINGS_BOX =
  "overflow-hidden rounded-xl border bg-card [&>*+*]:relative [&>*+*]:before:absolute [&>*+*]:before:inset-x-4.5 [&>*+*]:before:top-0 [&>*+*]:before:h-px [&>*+*]:before:bg-border";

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
      className={SETTINGS_BOX}
    >
      {children}
    </div>
  );
}

// The box, where what it holds is a list.
export function SettingsList({
  label,
  children,
}: {
  label: string;
  // Each an `li`.
  children: ReactNode;
}) {
  return (
    <ul aria-label={label} className={SETTINGS_BOX}>
      {children}
    </ul>
  );
}

// What a row of a thing starts with.
export function SettingsTile({ children }: { children: ReactNode }) {
  return (
    <span
      aria-hidden
      className="flex size-9 shrink-0 items-center justify-center rounded-lg border text-sm font-semibold [&>svg]:size-4 [&>svg]:text-muted-foreground"
    >
      {children}
    </span>
  );
}

export function SettingsRow({
  id,
  leading,
  title,
  detail,
  wrap = false,
  menu,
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
  // The row's ⋯, or the place held for one. It stays at the end of the
  // name's line however narrow the row is: the name shrinks, and then
  // what stands before it takes a line under the name.
  menu?: ReactNode;
}) {
  const name = (
    <>
      {leading}
      <div className={cn("min-w-0 flex-1", menu === undefined && "basis-40")}>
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
    </>
  );
  return (
    <div
      data-slot="settings-row"
      data-setting={id}
      tabIndex={id ? -1 : undefined}
      className={cn(
        "relative flex min-h-16 items-center gap-x-3 gap-y-2 px-4 py-2",
        menu === undefined && "flex-wrap",
        SHOWN,
      )}
    >
      {menu === undefined ? (
        <>
          {name}
          {children}
        </>
      ) : (
        <>
          <div className="flex min-w-0 flex-1 flex-wrap items-center gap-x-3 gap-y-2">
            {/* The tile stays with the name it stands for. */}
            <div className="flex min-w-0 flex-1 basis-32 items-center gap-x-3">
              {name}
            </div>
            {children}
          </div>
          {menu}
        </>
      )}
    </div>
  );
}

// What a read or a change failed with, beside the rows it is about.
// What a section with nothing to list says, in the box its rows would
// stand in.
export function SettingsEmpty({ children }: { children: ReactNode }) {
  return (
    <p className={cn(SETTINGS_BOX, "px-4 py-5 text-sm text-muted-foreground")}>
      {children}
    </p>
  );
}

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
        checked ? "bg-foreground" : "bg-input",
      )}
    >
      <span
        aria-hidden
        className={cn(
          "absolute top-0.5 left-0.5 size-4 rounded-full bg-background transition-transform motion-reduce:transition-none",
          checked && "translate-x-4",
        )}
      />
    </button>
  );
}

// How long a row looked for is waited on. A screen that does not draw
// it by then draws none.
const ROW_WAIT = 10_000;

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
      one.dataset.shown = "";
      one.addEventListener("blur", () => delete one.dataset.shown, {
        once: true,
      });
      shown();
      return true;
    };
    if (find()) return;
    const watch = new MutationObserver(() => {
      if (find()) stop();
    });
    const late = setTimeout(() => {
      stop();
      shown();
    }, ROW_WAIT);
    const stop = () => {
      watch.disconnect();
      clearTimeout(late);
    };
    watch.observe(at, { childList: true, subtree: true });
    return stop;
  }, [row, shown]);
  return root;
}

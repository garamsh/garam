import { Button } from "@garam/design/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuTrigger,
} from "@garam/design/ui/dropdown-menu";
import { cn } from "@garam/design/lib/class-names";
import { ChevronDownIcon, ChevronRightIcon } from "lucide-react";
import { type ReactNode, useId } from "react";

import { useT } from "../i18n";

// The page of one row of the list: the way back to the list, its name
// with what can be done to it, and its lines in one card.
export function Page({
  title,
  crumb,
  back,
  mark,
  actions,
  notice,
  children,
}: {
  title: string;
  // The last step of the path, the title where it is not told.
  crumb?: string;
  back: () => void;
  mark?: ReactNode;
  actions: ReactNode;
  notice?: ReactNode;
  children: ReactNode;
}) {
  const t = useT();
  return (
    <section aria-label={title} data-wide className="flex flex-col gap-4">
      <header className="flex flex-col gap-1">
        <nav
          aria-label={t("automations.path")}
          className="flex items-center gap-1.5 text-sm text-muted-foreground"
        >
          <button
            type="button"
            onClick={back}
            className="cursor-pointer rounded-sm outline-none hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring"
          >
            {t("automations.title")}
          </button>
          <ChevronRightIcon aria-hidden className="size-3.5" />
          <span className="truncate">{crumb ?? title}</span>
        </nav>
        <div className="flex min-h-11 flex-wrap items-center gap-3">
          <h1 className="screen-title">{title}</h1>
          {mark}
          <div className="ml-auto flex flex-wrap items-center gap-2">
            {actions}
          </div>
        </div>
      </header>
      {notice}
      <div className="divide-y rounded-xl border bg-card">{children}</div>
    </section>
  );
}

export function Line({
  label,
  children,
}: {
  label: string;
  children: ReactNode;
}) {
  const id = useId();
  return (
    <div
      role="group"
      aria-labelledby={id}
      className="flex min-w-0 flex-col gap-2 px-5 py-4 text-sm md:flex-row md:items-start md:gap-5"
    >
      <span id={id} className="shrink-0 pt-2 text-muted-foreground md:w-32">
        {label}
      </span>
      <div className="flex min-w-0 flex-1 flex-col items-start gap-3">
        {children}
      </div>
    </div>
  );
}

// A line that only says something, level with its label.
export function Said({ children }: { children: ReactNode }) {
  return <p className="min-h-9 content-center">{children}</p>;
}

export interface Option {
  value: string;
  label: string;
  // What is drawn before the label.
  mark?: ReactNode;
  // Why it cannot be chosen.
  why?: string;
}

// One choice of several, written on its button.
export function Pick({
  label,
  value,
  options,
  onChange,
  placeholder,
  disabled,
  className,
}: {
  label: string;
  value: string;
  options: Option[];
  onChange: (value: string) => void;
  placeholder?: string;
  disabled?: boolean;
  className?: string;
}) {
  const chosen = options.find((one) => one.value === value);
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button
          type="button"
          variant="outline"
          size="lg"
          disabled={disabled}
          aria-label={label}
          className={cn(
            "w-60 justify-start gap-2 border-input px-3 font-normal",
            className,
          )}
        >
          {chosen?.mark}
          <span className={cn("truncate", !chosen && "text-muted-foreground")}>
            {chosen?.label ?? placeholder}
          </span>
          <ChevronDownIcon aria-hidden className="ml-auto" />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="start" className="max-h-80 w-auto min-w-60">
        <DropdownMenuRadioGroup value={value} onValueChange={onChange}>
          {options.map((one) => (
            <DropdownMenuRadioItem
              key={one.value}
              value={one.value}
              disabled={!!one.why}
              className="gap-2"
            >
              {one.mark}
              {one.label}
              {one.why && (
                <span className="ml-auto pl-4 text-xs text-muted-foreground">
                  {one.why}
                </span>
              )}
            </DropdownMenuRadioItem>
          ))}
        </DropdownMenuRadioGroup>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

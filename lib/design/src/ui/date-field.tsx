"use client";

import { CalendarIcon, ChevronLeftIcon, ChevronRightIcon } from "lucide-react";
import { useState, type KeyboardEvent, type ReactElement } from "react";

import { cn } from "../lib/class-names";
import { Button } from "./button";
import { Popover, PopoverContent, PopoverTrigger } from "./popover";

/** A day as YYYY-MM-DD in this PC's time. */
const dayOf = (d: Date) =>
  `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(
    d.getDate(),
  ).padStart(2, "0")}`;

const monthOf = (day: string) => {
  const d = day ? new Date(`${day}T00:00:00`) : new Date();
  return new Date(d.getFullYear(), d.getMonth(), 1);
};

// How far each arrow goes in a grid of weeks.
const STEPS: Record<string, number> = {
  ArrowLeft: -1,
  ArrowRight: 1,
  ArrowUp: -7,
  ArrowDown: 7,
};

/**
 * One day, picked from a month. The browser's own date input writes in
 * the system's language; this one writes in the app's.
 */
export function DateField({
  id,
  value,
  onChange,
  language,
  words,
  className,
  trigger,
}: {
  id?: string;
  /** YYYY-MM-DD, empty where no day is picked. */
  value: string;
  onChange: (day: string) => void;
  /** The app's language as a locale, such as "ko". */
  language: string;
  words: {
    none: string;
    prevMonth: string;
    nextMonth: string;
    clear: string;
  };
  className?: string;
  /** The button that opens the month, in place of the field. */
  trigger?: ReactElement;
}) {
  const [open, setOpen] = useState(false);
  const [month, setMonth] = useState(() => monthOf(value));
  const say = (day: Date, options: Intl.DateTimeFormatOptions) =>
    new Intl.DateTimeFormat(language, options).format(day);

  const first = new Date(month);
  first.setDate(1 - first.getDay());
  const days = Array.from({ length: 42 }, (_, i) => {
    const d = new Date(first);
    d.setDate(first.getDate() + i);
    return d;
  });
  const today = dayOf(new Date());
  const shift = (n: number) =>
    setMonth(new Date(month.getFullYear(), month.getMonth() + n, 1));
  const pick = (day: string) => {
    onChange(day);
    setOpen(false);
  };
  const walk = (event: KeyboardEvent<HTMLDivElement>) => {
    const step = STEPS[event.key];
    if (step === undefined) return;
    const all = [...event.currentTarget.querySelectorAll("button")];
    const at = all.indexOf(event.target as HTMLButtonElement);
    if (at < 0) return;
    event.preventDefault();
    all[at + step]?.focus();
  };

  return (
    <Popover
      open={open}
      onOpenChange={(next) => {
        if (next) setMonth(monthOf(value));
        setOpen(next);
      }}
    >
      <PopoverTrigger asChild>
        {trigger ?? (
        <Button
          id={id}
          type="button"
          variant="outline"
          className={cn(
            "justify-between border-input bg-transparent font-normal dark:border-input dark:bg-transparent",
            className,
          )}
        >
          {value
            ? say(new Date(`${value}T00:00:00`), {
                year: "numeric",
                month: "long",
                day: "numeric",
                weekday: "short",
              })
            : words.none}
          <CalendarIcon aria-hidden className="text-muted-foreground" />
        </Button>
        )}
      </PopoverTrigger>
      <PopoverContent align="start" className="w-auto p-2">
        <div className="flex items-center justify-between gap-2 pb-1">
          <Button
            type="button"
            variant="ghost"
            size="icon-sm"
            aria-label={words.prevMonth}
            onClick={() => shift(-1)}
          >
            <ChevronLeftIcon aria-hidden />
          </Button>
          <span aria-live="polite" className="text-sm font-medium">
            {say(month, { year: "numeric", month: "long" })}
          </span>
          <Button
            type="button"
            variant="ghost"
            size="icon-sm"
            aria-label={words.nextMonth}
            onClick={() => shift(1)}
          >
            <ChevronRightIcon aria-hidden />
          </Button>
        </div>
        <div aria-hidden className="grid grid-cols-7">
          {days.slice(0, 7).map((d) => (
            <span
              key={d.getDay()}
              className="flex h-6 items-center justify-center text-xs text-muted-foreground"
            >
              {say(d, { weekday: "short" })}
            </span>
          ))}
        </div>
        <div className="grid grid-cols-7" onKeyDown={walk}>
          {days.map((d) => {
            const day = dayOf(d);
            return (
              <button
                key={day}
                type="button"
                aria-label={say(d, { dateStyle: "full" })}
                aria-pressed={day === value}
                aria-current={day === today ? "date" : undefined}
                onClick={() => pick(day)}
                className={cn(
                  "flex size-8 items-center justify-center rounded-md text-sm outline-none hover:bg-muted focus-visible:ring-3 focus-visible:ring-ring/50 touch:size-11",
                  d.getMonth() !== month.getMonth() && "text-muted-foreground",
                  day === today && "font-semibold",
                  day === value &&
                    "bg-foreground text-background hover:bg-foreground",
                )}
              >
                {d.getDate()}
              </button>
            );
          })}
        </div>
        {value && (
          <Button
            type="button"
            variant="ghost"
            size="sm"
            className="mt-1 w-full"
            onClick={() => pick("")}
          >
            {words.clear}
          </Button>
        )}
      </PopoverContent>
    </Popover>
  );
}

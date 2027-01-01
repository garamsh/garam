"use client";

import { ClockIcon } from "lucide-react";
import type { ComponentProps } from "react";

import { Input } from "../ui/input";

export const TIME_OF_DAY = /^([01]\d|2[0-3]):[0-5]\d$/;

// What the field shows for what was typed: an hour that takes no second
// digit, or has a colon typed after its first, moves on to the minutes,
// and a minute past 59 is not taken.
function typedTime(raw: string): string {
  let digits = raw.replace(/^\D*(\d):/, "0$1:").replace(/\D/g, "");
  if (Number(digits[0]) > 2 || Number(digits.slice(0, 2)) > 23)
    digits = `0${digits}`;
  if (Number(digits[2]) > 5) digits = digits.slice(0, 2);
  digits = digits.slice(0, 4);
  if (digits.length > 2) return `${digits.slice(0, 2)}:${digits.slice(2)}`;
  // A colon typed after a whole hour stays until the minutes come.
  return digits.length === 2 && raw.endsWith(":") ? `${digits}:` : digits;
}

// The time left when the field is, with what was not typed as zero.
export function filledTime(shown: string): string {
  if (shown === "") return "";
  const [hour, minute = ""] = shown.split(":");
  return `${hour.padStart(2, "0")}:${minute.padStart(2, "0")}`;
}

/**
 * A time of day as "HH:MM" on a 24-hour clock. The system's own time
 * field leaves the person in the hour after its two digits, so typing
 * "1308" there makes 08 o'clock.
 */
export function TimeField({
  value,
  change,
  ...props
}: Omit<ComponentProps<typeof Input>, "value" | "onChange"> & {
  value: string;
  change: (value: string) => void;
}) {
  return (
    <span className="relative flex">
      <Input
        {...props}
        type="text"
        inputMode="numeric"
        placeholder="00:00"
        value={value}
        onChange={(event) => change(typedTime(event.target.value))}
        onFocus={(event) => event.target.select()}
        onClick={(event) => event.currentTarget.select()}
        onBlur={() => change(filledTime(value))}
        className="h-9 w-44 pr-8 tabular-nums"
      />
      <ClockIcon
        aria-hidden
        className="pointer-events-none absolute top-1/2 right-3 size-4 -translate-y-1/2 text-muted-foreground"
      />
    </span>
  );
}

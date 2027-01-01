"use client";

import type { ComponentProps } from "react";

import { DateField } from "../ui/date-field";
import { TIME_OF_DAY, TimeField } from "./time-field";

// The day and the time of "YYYY-MM-DDTHH:MM", either of which may not
// be written yet.
export const partsOf = (value: string) => {
  const [day = "", time = ""] = value.split("T");
  return { day, time };
};

const joined = (day: string, time: string) =>
  day || time ? `${day}T${time}` : "";

// Whether both the day and the time are written.
export const isWhole = (value: string) => {
  const { day, time } = partsOf(value);
  return !!day && TIME_OF_DAY.test(time);
};

/**
 * A day and a time of day on a 24-hour clock. The system's own field
 * for both writes the hour as the system's language has it.
 */
export function DayAndTime({
  id,
  value,
  change,
  language,
  words,
}: {
  id?: string;
  // "YYYY-MM-DDTHH:MM", a part of it while one is written, or empty.
  value: string;
  change: (value: string) => void;
  language: string;
  words: ComponentProps<typeof DateField>["words"] & { time: string };
}) {
  const { day, time } = partsOf(value);
  return (
    <div className="flex gap-2">
      <DateField
        id={id}
        value={day}
        onChange={(next) => change(joined(next, next ? time : ""))}
        language={language}
        words={words}
        // As tall as the time beside it.
        className="h-9 min-w-40 flex-1 touch:h-11"
      />
      <TimeField
        aria-label={words.time}
        value={time}
        change={(next) => change(joined(day, next))}
      />
    </div>
  );
}

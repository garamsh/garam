import { Every, type Schedule } from "../core/hub";
import type { useFormat, useT } from "../i18n";
import type { Word } from "../messages.en";

// The weekdays Monday first, each with the core's number for it, which
// counts from 0 for Sunday, and the word for its name.
export const WEEKDAYS = [
  [1, "schedule.monday"],
  [2, "schedule.tuesday"],
  [3, "schedule.wednesday"],
  [4, "schedule.thursday"],
  [5, "schedule.friday"],
  [6, "schedule.saturday"],
  [0, "schedule.sunday"],
] as const satisfies readonly (readonly [number, Word])[];

type Say = ReturnType<typeof useT>;

// "Monday", "Monday and Friday", "Monday, Wednesday and Friday".
const listed = (t: Say, words: string[]) =>
  words.length < 2
    ? words.join("")
    : t("schedule.and", {
        rest: words.slice(0, -1).join(t("schedule.comma")),
        last: words[words.length - 1],
      });

// A schedule in words: "Every 15 minutes", "Every day at 09:00" or
// "Every Monday and Friday at 09:00".
export function scheduleWords(
  t: Say,
  { every, interval, at, days }: Schedule,
): string {
  switch (every) {
    case Every.EveryMinutes:
      return interval === 1
        ? t("schedule.minute")
        : t("schedule.minutes", { count: interval });
    case Every.EveryHours:
      return interval === 1
        ? t("schedule.hour")
        : t("schedule.hours", { count: interval });
    case Every.EveryDay:
      return t("schedule.day", { at });
    case Every.EveryWeek: {
      const on = WEEKDAYS.filter(([day]) => days?.includes(day));
      return t("schedule.week", {
        days: listed(
          t,
          on.map(([, name]) => t(name)),
        ),
        at,
      });
    }
    default:
      // Go's zero value, which the core never answers.
      return every satisfies Every.$zero;
  }
}

// A moment as "Sat, Dec 12, 09:00", in the computer's local time and
// the person's language.
export function moment(
  format: ReturnType<typeof useFormat>,
  time: string,
): string {
  return format.dateTime(time, {
    weekday: "short",
    day: "numeric",
    month: "short",
    hour: "2-digit",
    hour12: false,
    minute: "2-digit",
  });
}

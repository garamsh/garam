import type { useFormat } from "../i18n";

// How long ago a message is written as a time, a weekday or a date: the
// time within the day, the weekday within the week.
export function sentWhen(
  at: string,
  now: Date,
  format: ReturnType<typeof useFormat>,
) {
  const day = 24 * 60 * 60 * 1000;
  const start = new Date(now).setHours(0, 0, 0, 0);
  const sent = new Date(at).getTime();
  if (sent >= start)
    return format.time(at, { hour: "numeric", minute: "2-digit" });
  if (sent >= start - 6 * day) return format.date(at, { weekday: "short" });
  return format.date(at, { month: "short", day: "numeric" });
}

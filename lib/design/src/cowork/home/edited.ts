/**
 * How many calendar days lie between a change and now: 0 today, 1
 * yesterday. Days are those of `timeZone`, the reader's own where none
 * is named.
 */
export function daysBefore(
  at: string | number,
  now: Date,
  timeZone?: string,
): number {
  const parts = dayParts(timeZone);
  // "2026-12-24", which reads as that day's midnight in UTC.
  const day = (d: Date) => Date.parse(parts.format(d));
  return (day(now) - day(new Date(at))) / 86_400_000;
}

const dayParts = (timeZone?: string) =>
  new Intl.DateTimeFormat("en-CA", {
    timeZone,
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
  });

/** Whether edited() writes a change as a date with its year. */
export function saysYear(
  at: string | number,
  now: Date,
  timeZone?: string,
): boolean {
  const parts = dayParts(timeZone);
  const year = (d: Date) => parts.format(d).slice(0, 4);
  return daysBefore(at, now, timeZone) >= 7 && year(new Date(at)) !== year(now);
}

/**
 * How long ago a page was changed, in the reader's language: the minutes
 * or hours of the same day, then yesterday, the weekday within a week and
 * the date before that. Days are those of `timeZone`, the reader's own
 * where none is named, as a server drawing for them must name it.
 */
export function edited(
  at: string | number,
  now: Date,
  locale: string,
  justNow: string,
  timeZone?: string,
): string {
  const then = new Date(at);
  const days = daysBefore(at, now, timeZone);
  const relative = new Intl.RelativeTimeFormat(locale, {
    numeric: "auto",
    style: "short",
  });
  // English shortens with a period, which the app's own words leave out.
  const ago = (count: number, unit: Intl.RelativeTimeFormatUnit) =>
    relative.format(count, unit).replace(/\b(min|hr)\./, "$1");
  if (days <= 0) {
    const minutes = Math.floor((now.getTime() - then.getTime()) / 60_000);
    if (minutes < 1) return justNow;
    if (minutes < 60) return ago(-minutes, "minute");
    return ago(-Math.floor(minutes / 60), "hour");
  }
  if (days === 1) return ago(-1, "day");
  return new Intl.DateTimeFormat(
    locale,
    days < 7
      ? { weekday: "long", timeZone }
      : {
          month: "short",
          day: "numeric",
          year: saysYear(at, now, timeZone) ? "numeric" : undefined,
          timeZone,
        },
  ).format(then);
}

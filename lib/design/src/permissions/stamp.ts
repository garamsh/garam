import { daysBefore } from "../cowork/home/edited";

/**
 * When something was done, to the minute: today by that word, another
 * day by its date, with the year where it is not this one.
 */
export function stamp(
  at: string,
  now: Date,
  locale: string,
  timeZone?: string,
): string {
  const then = new Date(at);
  const time = new Intl.DateTimeFormat(locale, {
    hour: "2-digit",
    minute: "2-digit",
    hourCycle: "h23",
    timeZone,
  }).format(then);
  if (daysBefore(at, now, timeZone) === 0) {
    const today = new Intl.RelativeTimeFormat(locale, {
      numeric: "auto",
    }).format(0, "day");
    return `${today} ${time}`;
  }
  const year = (of: Date) =>
    new Intl.DateTimeFormat("en-CA", { year: "numeric", timeZone }).format(of);
  const day = new Intl.DateTimeFormat(locale, {
    month: locale.startsWith("ko") ? "long" : "short",
    day: "numeric",
    year: year(then) === year(now) ? undefined : "numeric",
    timeZone,
  }).format(then);
  return `${day} ${time}`;
}

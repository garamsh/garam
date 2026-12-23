/**
 * How long ago a page was changed, in the reader's language: the minutes
 * or hours of the same day, then yesterday, the weekday within a week and
 * the date before that.
 */
export function edited(
  at: string | number,
  now: Date,
  locale: string,
  justNow: string,
): string {
  const then = new Date(at);
  const midnight = (d: Date) => new Date(d).setHours(0, 0, 0, 0);
  // Rounded: a day a clock change shortened or lengthened is one day.
  const days = Math.round((midnight(now) - midnight(then)) / 86_400_000);
  const ago = new Intl.RelativeTimeFormat(locale, { numeric: "auto" });
  if (days <= 0) {
    const minutes = Math.floor((now.getTime() - then.getTime()) / 60_000);
    if (minutes < 1) return justNow;
    if (minutes < 60) return ago.format(-minutes, "minute");
    return ago.format(-Math.floor(minutes / 60), "hour");
  }
  if (days === 1) return ago.format(-1, "day");
  return new Intl.DateTimeFormat(
    locale,
    days < 7
      ? { weekday: "long" }
      : {
          month: "long",
          day: "numeric",
          year:
            then.getFullYear() === now.getFullYear() ? undefined : "numeric",
        },
  ).format(then);
}

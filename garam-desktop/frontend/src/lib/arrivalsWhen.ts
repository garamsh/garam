import type { useFormat } from "../i18n";

const DAY = 24 * 60 * 60 * 1000;

// The days from today to the day of `at`, in this PC's time.
const daysFrom = (at: Date) =>
  Math.round(
    (new Date(at).setHours(0, 0, 0, 0) - new Date().setHours(0, 0, 0, 0)) / DAY,
  );

// How the Inbox screens write a time: today's by the clock, yesterday's
// by its word and an older one by its date.
export function arrivalsWhen(
  format: ReturnType<typeof useFormat>,
  spoken: string,
) {
  const near = new Intl.RelativeTimeFormat(spoken, { numeric: "auto" });
  return (at: string) => {
    const then = new Date(at);
    const from = daysFrom(then);
    if (from === 0)
      return format.time(then, { hour: "2-digit", minute: "2-digit" });
    if (from === -1) return near.format(from, "day");
    const year = then.getFullYear() !== new Date().getFullYear();
    return format.date(then, {
      year: year ? "numeric" : undefined,
      month: "short",
      day: "numeric",
    });
  };
}

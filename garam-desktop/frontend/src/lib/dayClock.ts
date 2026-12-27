import type { useFormat } from "../i18n";

const DAY = 86_400_000;

// dayClock is a time as useFormat writes it. One of another day carries
// its weekday, or its date where the weekday could be another week's.
export function dayClock(
  at: string,
  format: ReturnType<typeof useFormat>,
): string {
  const time = {
    hour: "2-digit",
    minute: "2-digit",
    hourCycle: "h23",
  } as const;
  const days = Math.abs(
    Math.round(
      (new Date(at).setHours(0, 0, 0, 0) - new Date().setHours(0, 0, 0, 0)) /
        DAY,
    ),
  );
  if (days === 0) return format.time(at, time);
  if (days > 6)
    return format.dateTime(at, { month: "short", day: "numeric", ...time });
  return `${format.dateTime(at, { weekday: "long" })} ${format.time(at, time)}`;
}

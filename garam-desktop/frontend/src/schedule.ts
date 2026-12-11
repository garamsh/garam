import { Every, type Schedule } from "./hub";

// The weekdays Monday first, each with the core's number for it, which
// counts from 0 for Sunday.
export const WEEKDAYS = [
  [1, "Monday"],
  [2, "Tuesday"],
  [3, "Wednesday"],
  [4, "Thursday"],
  [5, "Friday"],
  [6, "Saturday"],
  [0, "Sunday"],
] as const;

// "Monday", "Monday and Friday", "Monday, Wednesday and Friday".
const listed = (words: string[]) =>
  words.length < 2
    ? words.join("")
    : `${words.slice(0, -1).join(", ")} and ${words[words.length - 1]}`;

// A schedule in words: "Every 15 minutes", "Every day at 09:00" or
// "Every Monday and Friday at 09:00".
export function scheduleWords({ every, interval, at, days }: Schedule): string {
  switch (every) {
    case Every.EveryMinutes:
      return interval === 1 ? "Every minute" : `Every ${interval} minutes`;
    case Every.EveryHours:
      return interval === 1 ? "Every hour" : `Every ${interval} hours`;
    case Every.EveryDay:
      return `Every day at ${at}`;
    case Every.EveryWeek: {
      const on = WEEKDAYS.filter(([day]) => days?.includes(day));
      return `Every ${listed(on.map(([, name]) => name))} at ${at}`;
    }
    default:
      // Go's zero value, which the core never answers.
      return every satisfies Every.$zero;
  }
}

// A moment as "Sat 12 Dec, 09:00", in the computer's local time.
export function moment(time: string): string {
  return new Date(time).toLocaleString("en-GB", {
    weekday: "short",
    day: "numeric",
    month: "short",
    hour: "2-digit",
    minute: "2-digit",
  });
}

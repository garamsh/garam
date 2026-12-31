import { type AutomationRow, Every, type Schedule } from "../core/hub";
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
type Format = ReturnType<typeof useFormat>;

// What starts a row, which its icon and the filter go by. A wait is of
// the time or of GitHub, by what it waits for.
export type StartedBy = "time" | "message" | "github" | "request";

export const STARTS: [StartedBy, Word][] = [
  ["time", "automations.kind.time"],
  ["message", "automations.kind.message"],
  ["github", "automations.kind.github"],
  ["request", "automations.kind.request"],
];

export const STATES: Record<string, Word | undefined> = {
  on: "automations.state.on",
  waiting: "automations.state.waiting",
  off: "automations.state.off",
  held: "automations.state.held",
  failed: "automations.state.failed",
  done: "automations.state.done",
  stopped: "automations.state.stopped",
};

export const keyOf = (row: AutomationRow) =>
  row.automation
    ? row.automation.id
    : row.wait
      ? `wait:${row.bot}:${row.wait.id}`
      : `message:${row.bot}`;

export function startedBy(row: AutomationRow): StartedBy {
  if (row.kind === "wait") return row.wait?.for ? "github" : "time";
  return row.kind as StartedBy;
}

// Whether it starts once and ends.
export const once = (row: AutomationRow) =>
  row.kind === "github" || row.kind === "wait";

// What a wait is for, as the core names it, read back into what it is
// of. A name it cannot read is shown as it stands.
function watched(t: Say, about: string): string {
  const ci = /^the CI run of (.+)#(\d+)$/.exec(about);
  if (ci) return t("automations.when.ci", { repository: ci[1], number: ci[2] });
  const pull = /^pull request (.+)#(\d+)$/.exec(about);
  if (pull)
    return t("automations.when.merged", {
      repository: pull[1],
      number: pull[2],
    });
  return about;
}

// Several days read as one word where they have one, and by their short
// names otherwise.
function weekly(
  t: Say,
  format: Format,
  days: readonly number[],
  at: string,
): string {
  const chosen = WEEKDAYS.filter(([day]) => days.includes(day));
  if (chosen.length === 1)
    return t("automations.when.weekly", { days: t(chosen[0][1]), at });
  if (chosen.length === WEEKDAYS.length)
    return t("automations.when.daily", { at });
  const weekend = (day: number) => day === 6 || day === 0;
  if (chosen.length === 5 && !chosen.some(([day]) => weekend(day)))
    return t("automations.when.weekdays", { at });
  if (chosen.length === 2 && chosen.every(([day]) => weekend(day)))
    return t("automations.when.weekends", { at });
  return t("automations.when.weekly", {
    days: chosen
      .map(([day]) => shortWeekday(format, day))
      .join(t("schedule.comma")),
    at,
  });
}

// 1 January 2024 was a Monday.
export const shortWeekday = (format: Format, day: number) =>
  format.date(new Date(2024, 0, day || 7), { weekday: "short" });

function scheduleShort(
  t: Say,
  format: Format,
  { every, interval, at: kept, days }: Schedule,
): string {
  // The schedule keeps its time of day as "18:00".
  const [hour, minute] = (kept ?? "").split(":").map(Number);
  const at = kept ? clock(format, new Date(2024, 0, 1, hour, minute)) : "";
  switch (every) {
    case Every.EveryMinutes:
      return t("automations.when.minutes", { count: interval });
    case Every.EveryHours:
      return t("automations.when.hours", { count: interval });
    case Every.EveryWeek:
      return weekly(t, format, days ?? [], at);
    default:
      return t("automations.when.daily", { at });
  }
}

const clock = (format: Format, at: Date) =>
  format.time(at, { hour: "numeric", minute: "2-digit" });

const day = (format: Format, at: Date) =>
  format.date(at, { month: "long", day: "numeric" });

// "Today 18:00", "Tomorrow 09:00", or the day with its time.
export function near(
  t: Say,
  format: Format,
  time: string,
  now = new Date(),
): string {
  const at = new Date(time);
  const same = (days: number) => {
    const other = new Date(now);
    other.setDate(now.getDate() + days);
    return at.toDateString() === other.toDateString();
  };
  const values = { time: clock(format, at) };
  if (same(0)) return t("automations.today", values);
  if (same(1)) return t("automations.tomorrow", values);
  return t("automations.day", { day: day(format, at), ...values });
}

export function whenWords(t: Say, format: Format, row: AutomationRow): string {
  if (row.kind === "message") return t("automations.kind.message");
  if (row.wait) {
    if (row.wait.for) return watched(t, row.wait.for);
    const at = new Date(row.wait.at);
    return t("automations.day", {
      day: day(format, at),
      time: clock(format, at),
    });
  }
  const spec = row.automation!.spec;
  if (spec.github) {
    const { repository, pullRequest, ref, checks } = spec.github;
    const values = { repository, number: String(pullRequest ?? ref ?? "") };
    return t(
      checks ? "automations.when.ci" : "automations.when.merged",
      values,
    );
  }
  if (spec.schedule) return scheduleShort(t, format, spec.schedule);
  return t("automations.kind.request");
}

// What it does, and whether those are the app's words rather than the
// owner's or the bot's.
export function jobWords(
  t: Say,
  row: AutomationRow,
): { text: string; ours: boolean } {
  if (row.kind === "message")
    return { text: t("automations.jobMessage"), ours: true };
  if (row.wait)
    return row.wait.note
      ? { text: row.wait.note, ours: false }
      : { text: t("automations.jobWait"), ours: true };
  return { text: row.automation!.instruction, ours: false };
}

// When it runs next, or until when it waits, and the moment the column
// is sorted by.
export function nextRun(
  t: Say,
  format: Format,
  row: AutomationRow,
): { text: string; at: string } {
  const none = { text: "", at: "" };
  if (row.state === "off" || row.state === "done") return none;
  const until = (at: string) => ({
    text: t("automations.until", { day: day(format, new Date(at)) }),
    at,
  });
  if (row.wait) {
    if (row.wait.for) return until(row.wait.at);
    if (row.state === "stopped") return none;
    return { text: near(t, format, row.wait.at), at: row.wait.at };
  }
  const status = row.automation?.status;
  if (!status) return none;
  if (row.kind === "github") return status.until ? until(status.until) : none;
  if (row.state === "stopped" || status.held || !status.nextAt) return none;
  return { text: near(t, format, status.nextAt), at: status.nextAt };
}

// Why the last start failed, in the screen's words.
export function failureWords(t: Say, error: string): string {
  switch (error) {
    case "model":
      return t("automations.noModel");
    case "githubExpired":
      return t("automations.githubExpired");
    case "githubUngiven":
      return t("automations.githubUngiven");
    case "githubUnreadable":
      return t("automations.githubUnreadable");
    case "githubInterrupted":
      return t("automations.githubInterrupted");
  }
  return t("automations.failed", { reason: error });
}

import { translate } from "../i18n";
import type { Bot } from "../core/place";
import type { ChatBot } from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/place";
import type { Word } from "../messages.en";

export type Kind =
  | "unresponsive"
  | "failed"
  | "paused"
  | "pausing"
  | "working"
  | "ready"
  | "starting"
  | "notReady"
  | "notRunning"
  | "unreported";

// What keeps a running Bot from taking a task, by condition reason.
const BLOCKERS = [
  "WaitingForWorkspace",
  "WaitingForGateway",
  "MessageSourceUnavailable",
  "NoMessageSource",
  "NoWorkspace",
  "HarnessMismatch",
  "AdapterUnavailable",
  "AuthExhausted",
  "EgressLimit",
  "DiskFull",
] as const;

function isBlocker(reason: string): reason is (typeof BLOCKERS)[number] {
  return (BLOCKERS as readonly string[]).includes(reason);
}

// The one state a Bot is shown in, with the sentence under its name and
// the moment the row's age counts from.
export interface BotState {
  kind: Kind;
  sentence: string;
  since?: string;
  // It waits for a sign-in to its AI.
  signIn?: boolean;
}

// What the daemon says of a Bot no login is there for (bot ADR 0070).
const NO_LOGIN = [
  "auth expired",
  "the account needs a sign-in",
  "the place holds no usable account",
  "the place keeps no login",
  "this bot runs unisolated and needs a sign-in",
];

// And of one it will not run confined, each by its opening words.
const CONFINED: [string, Word][] = [
  ["a confined bot runs on a personal plan", "assign.unable.plan"],
  ["this PC holds settings of the engine", "assign.unable.managed"],
  ["the engine as it is installed here", "assign.unable.engine"],
  ["it is yet to be seen whose plan", "transcript.engineUnanswered"],
];

// A word of the app in a language, with each {name} filled in.
export type Say = (
  word: Word,
  values?: Record<string, string | number>,
) => string;

const english: Say = (word, values) => translate("en", word, values);

// clock is a time of day on 24 hours, written by the language's own
// writer (useFormat().time).
export function clock(
  time: string,
  write: (at: string, options: Intl.DateTimeFormatOptions) => string,
): string {
  return write(time, { hour: "numeric", minute: "2-digit" });
}

// The word every screen says a state with; none for a bot nothing has
// reported on, which gets no mark either.
export function botStateWord(kind: Kind, t: Say): string {
  return kind === "unreported" ? "" : t(`state.${kind}`);
}

// taskName is how a task's summary reads. The daemon names a task a
// message started by who sent it, in English whatever the app's words.
export function taskName(summary: string, t: Say): string {
  if (summary === "Message") return t("work.message");
  const sender = /^Message from (.+)$/.exec(summary)?.[1];
  return sender ? t("work.messageFrom", { sender }) : summary;
}

// stateOf picks a Bot's one state. A pause the person set outranks what
// the daemon reports, and a fault outranks the task it interrupted.
export function stateOf(
  { stopped, stopping, fault, activity: { current }, available, keySpent }: Bot,
  t: Say,
  time: (at: string) => string,
  // A time that may be of another day.
  day: (at: string) => string = time,
): BotState {
  const since = (at: string) => t("state.since", { time: time(at) });
  if (stopped) {
    return {
      kind: "paused",
      sentence: available ? since(available.since) : t("state.takesNoWork"),
    };
  }
  const reason = available?.status === "True" ? undefined : available?.reason;
  if (fault === "unresponsive") {
    const at = time(available!.since);
    return {
      kind: "unresponsive",
      sentence: current
        ? t("state.noWordDuring", {
            time: at,
            task: taskName(current.summary, t),
          })
        : t("state.noWord", { time: at }),
      since: available!.since,
    };
  }
  if (fault === "failed") {
    return {
      kind: "failed",
      sentence:
        reason === "BotInvalid" ? t("state.invalid") : since(available!.since),
      since: available!.since,
    };
  }
  if (stopping) {
    return {
      kind: "pausing",
      sentence: current
        ? t("state.afterTask", { task: taskName(current.summary, t) })
        : t("state.afterItsTask"),
      since: current?.startedAt,
    };
  }
  // The daemon does not know it: its gateway refuses the key's requests.
  if (keySpent) {
    return {
      kind: "notReady",
      sentence: t("state.keyLimit", { time: day(dayLimitEnds()) }),
    };
  }
  if (current) {
    return {
      kind: "working",
      sentence: taskName(current.summary, t),
      since: current.startedAt,
    };
  }
  if (!available) {
    return { kind: "unreported", sentence: t("state.noReport") };
  }
  if (available.status === "True") {
    return { kind: "ready", sentence: t("state.waiting") };
  }
  if (reason === "Starting") {
    return { kind: "starting", sentence: t("state.notTaking") };
  }
  if (reason === "Stopped") {
    return { kind: "notRunning", sentence: since(available.since) };
  }
  const back = limitEnds(available);
  if (back) {
    return {
      kind: "notReady",
      sentence: t("state.usageLimit", { time: day(back) }),
    };
  }
  const why = available.message ?? "";
  if (NO_LOGIN.some((opening) => why.startsWith(opening))) {
    return {
      kind: "notReady",
      sentence: t("state.signInNeeded"),
      signIn: true,
    };
  }
  const confined = CONFINED.find(([opening]) => why.startsWith(opening));
  if (confined) return { kind: "notReady", sentence: t(confined[1]) };
  if (reason === "AuthExhausted" && available.message) {
    // Only Claude Code is looked for before a Bot runs on it.
    if (available.message.startsWith("the engine is not installed")) {
      return { kind: "notReady", sentence: t("claude.notInstalled") };
    }
    if (available.message.startsWith("the engine's version on this PC")) {
      return { kind: "notReady", sentence: t("blocker.EngineOutdated") };
    }
    // No engine named when it ends.
    if (available.message === "auth exhausted, reset unknown") {
      return { kind: "notReady", sentence: t("state.usageLimitUnknown") };
    }
    if (available.message.startsWith("auth not confirmed")) {
      return { kind: "notReady", sentence: t("transcript.engineUnanswered") };
    }
    return { kind: "notReady", sentence: available.message };
  }
  // A queued Bot's place says where it waits as "position N of M"
  // (interface 1 STA-2, release 0.12.0).
  if (reason === "Queued") {
    const place = /position (\d+) of (\d+)/.exec(available.message ?? "");
    return {
      kind: "notReady",
      sentence: place
        ? t("blocker.QueuedAt", { position: place[1], waiting: place[2] })
        : t("blocker.Queued"),
      since: available.since,
    };
  }
  return {
    kind: "notReady",
    sentence: isBlocker(available.reason)
      ? t(`blocker.${available.reason}`)
      : since(available.since),
  };
}

// Whether the Bot has its task in hand now: one that is stopped or at
// fault holds none, whatever the hub still says it gave.
export function atWork({
  stopped,
  fault,
  activity: { current },
}: Bot): boolean {
  return !stopped && !fault && Boolean(current);
}

// dayLimitEnds is when a model key's limit of a day begins anew: the
// next midnight by UTC (ADR-0444).
export function dayLimitEnds(now: number = Date.now()): string {
  const day = 24 * 60 * 60_000;
  return new Date((Math.floor(now / day) + 1) * day).toISOString();
}

// limitEnds is when a Bot whose accounts all reached a usage limit goes
// on, which the daemon says as "auth exhausted, resumes" and a time.
export function limitEnds(available: Bot["available"]): string | undefined {
  if (available?.status === "True" || available?.reason !== "AuthExhausted") {
    return undefined;
  }
  const at = /^auth exhausted, resumes (\S+)$/.exec(available.message ?? "");
  return at && !Number.isNaN(Date.parse(at[1]!)) ? at[1] : undefined;
}

// age reads as "4 min", "3 h" or "2 d".
export function age(since: string, now: number, t: Say = english): string {
  const minutes = Math.max(0, Math.floor((now - Date.parse(since)) / 60_000));
  if (minutes < 60) return t("age.minutes", { count: minutes });
  const hours = Math.floor(minutes / 60);
  return hours < 24
    ? t("age.hours", { count: hours })
    : t("age.days", { count: Math.floor(hours / 24) });
}

// The bots that work in a further chat of theirs.
export function atWorkInChats(chatBots: Record<string, ChatBot | undefined>) {
  return new Set(
    Object.values(chatBots)
      .filter((one) => one !== undefined && atWork(one.state))
      .map((one) => one!.of),
  );
}

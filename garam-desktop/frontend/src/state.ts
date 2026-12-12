import { translate } from "./i18n";
import type { Bot } from "./place";
import type { Word } from "./messages.en";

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

// The word that says each state.
export const WORDS: Record<Kind, string> = {
  working: "Working",
  ready: "Ready",
  starting: "Starting",
  notReady: "Not ready",
  pausing: "Pausing",
  paused: "Paused",
  notRunning: "Not running",
  unreported: "Unknown",
  unresponsive: "Not responding",
  failed: "Failed to start",
};

// The one state a Bot is shown in, with the sentence under its name and
// the moment the row's age counts from.
export interface BotState {
  kind: Kind;
  sentence: string;
  since?: string;
}

// What keeps a running Bot from taking a task, by condition reason.
const BLOCKERS: Record<string, string> = {
  WaitingForWorkspace: "Waiting for its workspace",
  WaitingForGateway: "Waiting for the model gateway",
  MessageSourceUnavailable: "Cannot reach its messages",
  NoMessageSource: "Has nowhere to get messages from",
  NoWorkspace: "Has no workspace",
  HarnessMismatch: "Its agent does not match its setup",
  AdapterUnavailable: "Its agent is not available",
  AuthExhausted: "No AI account is ready",
};

export function clock(time: string): string {
  return new Date(time).toLocaleTimeString("en-GB", {
    hour: "2-digit",
    minute: "2-digit",
  });
}

// stateOf picks a Bot's one state. A pause the person set outranks what
// the daemon reports, and a fault outranks the task it interrupted.
export function stateOf({
  stopped,
  stopping,
  fault,
  activity: { current },
  available,
}: Bot): BotState {
  if (stopped) {
    return {
      kind: "paused",
      sentence: available
        ? `since ${clock(available.since)}`
        : "Taking no work",
    };
  }
  const reason = available?.status === "True" ? undefined : available?.reason;
  if (fault === "unresponsive") {
    const during = current ? `, during ${current.summary}` : "";
    return {
      kind: "unresponsive",
      sentence: `No word from it since ${clock(available!.since)}${during}`,
      since: available!.since,
    };
  }
  if (fault === "failed") {
    return {
      kind: "failed",
      sentence:
        reason === "BotInvalid"
          ? "Its setup is not valid"
          : `since ${clock(available!.since)}`,
      since: available!.since,
    };
  }
  if (stopping) {
    return {
      kind: "pausing",
      sentence: current
        ? `after the current task (${current.summary})`
        : "after its current task",
      since: current?.startedAt,
    };
  }
  if (current) {
    return {
      kind: "working",
      sentence: current.summary,
      since: current.startedAt,
    };
  }
  if (!available) {
    return { kind: "unreported", sentence: "No report from this bot yet" };
  }
  if (available.status === "True") {
    return { kind: "ready", sentence: "Waiting for new messages" };
  }
  if (reason === "Starting") {
    return { kind: "starting", sentence: "Not taking messages yet" };
  }
  if (reason === "Stopped") {
    return { kind: "notRunning", sentence: `since ${clock(available.since)}` };
  }
  // The daemon words an exhausted account itself ("auth exhausted,
  // resumes 15:04").
  if (reason === "AuthExhausted" && available.message) {
    return { kind: "notReady", sentence: available.message };
  }
  return {
    kind: "notReady",
    sentence: BLOCKERS[available.reason] ?? `since ${clock(available.since)}`,
  };
}

// waitsForModel says the Bot is running and waits for its model: the
// gateway, or the place's Claude login it uses in its place.
export function waitsForModel({ stopped, available }: Bot): boolean {
  return (
    !stopped &&
    available?.status !== "True" &&
    available?.reason === "WaitingForGateway"
  );
}

// age reads as "4 min", "3 h" or "2 d".
export function age(
  since: string,
  now: number,
  t: (word: Word, values?: Record<string, number>) => string = (word, values) =>
    translate("en", word, values),
): string {
  const minutes = Math.max(0, Math.floor((now - Date.parse(since)) / 60_000));
  if (minutes < 60) return t("age.minutes", { count: minutes });
  const hours = Math.floor(minutes / 60);
  return hours < 24
    ? t("age.hours", { count: hours })
    : t("age.days", { count: Math.floor(hours / 24) });
}

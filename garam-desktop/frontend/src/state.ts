import type { Bot } from "./place";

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

// The words, in the order the verdict counts them.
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

// What keeps a running Bot from taking a task, by the condition's reason.
const BLOCKERS: Record<string, string> = {
  WaitingForWorkspace: "Waiting for its workspace",
  WaitingForGateway: "Waiting for the model gateway",
  MessageSourceUnavailable: "Cannot reach its messages",
  NoMessageSource: "Has nowhere to get messages from",
  NoWorkspace: "Has no workspace",
  HarnessMismatch: "Its agent does not match its setup",
  AdapterUnavailable: "Its agent is not available",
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
  activity: { current },
  available,
}: Bot): BotState {
  if (stopped) {
    return {
      kind: "paused",
      sentence: available
        ? `Since ${clock(available.since)}`
        : "Taking no work",
    };
  }
  const reason = available?.status === "True" ? undefined : available?.reason;
  if (reason === "Unresponsive") {
    const during = current ? `, during ${current.summary}` : "";
    return {
      kind: "unresponsive",
      sentence: `Stopped responding at ${clock(available!.since)}${during}`,
      since: available!.since,
    };
  }
  if (reason === "Failed" || reason === "BotInvalid") {
    return {
      kind: "failed",
      sentence:
        reason === "BotInvalid"
          ? "Its setup is not valid"
          : `Did not start at ${clock(available!.since)}`,
      since: available!.since,
    };
  }
  if (stopping) {
    return {
      kind: "pausing",
      sentence: current
        ? `After it finishes ${current.summary}`
        : "After its current task",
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
    return { kind: "starting", sentence: "Getting ready to work" };
  }
  if (reason === "Stopped") {
    return { kind: "notRunning", sentence: "Nothing is running it" };
  }
  return {
    kind: "notReady",
    sentence: BLOCKERS[available.reason] ?? "Cannot take a message",
  };
}

export function needsYou(kind: Kind): boolean {
  return kind === "unresponsive" || kind === "failed";
}

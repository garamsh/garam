import { BOT_STATUS, type StatusTone } from "@garam/design/lib/bot-status";

import { type Availability, AvailabilityStatus } from "../core/hub";
import type { Presence } from "../core/teamCore";
import type { useT } from "../i18n";

// The state of a bot on a cluster, one of the console's
// (`BOT_STATUS`), or not checked where garam did not answer.
export type PlacedState = keyof typeof BOT_STATUS | "notChecked";

// The colour of each tone's dot.
export const TONE_DOT: Record<StatusTone, string> = {
  ok: "bg-ok",
  warn: "bg-warn",
  danger: "bg-danger",
  info: "bg-info",
  accent: "bg-primary",
  neutral: "bg-muted-foreground",
};

// The state of a bot on a cluster from garam's judgement (ADR-0197), as
// the console derives it: its reason is read, never shown.
const STARTING = new Set([
  "Queued",
  "Starting",
  "WaitingForWorkspace",
  "WaitingForGateway",
  "NotReady",
]);
export function availabilityState({
  status,
  reason,
}: Pick<Availability, "status" | "reason">): keyof typeof BOT_STATUS {
  if (status === AvailabilityStatus.StatusTrue) return "working";
  if (status === AvailabilityStatus.StatusFalse) {
    if (reason === "BotInvalid") return "setupFailed";
    // A bot its cluster runs none of is stopped: garam did not make it, or
    // someone stopped it.
    if (["Stopped", "Paused", "DiskFull", "NotFromGaram"].includes(reason)) {
      return "stopped";
    }
    if (STARTING.has(reason)) return "starting";
    return "notResponding";
  }
  if (reason === "PlaceUnreachable") return "placeOffline";
  if (reason === "NotReported") return "noReport";
  return "notResponding";
}

// Why a bot on a cluster is marked as not there, in the words its state
// is shown in; nothing for anyone else, whose status says it.
export function whyAway(
  t: ReturnType<typeof useT>,
  { status, judged, reason }: Presence,
): string | undefined {
  if (status !== "offline" || !judged) return undefined;
  const state = availabilityState({
    status: judged as AvailabilityStatus,
    reason,
  });
  return t(`orgBots.state.${state}`);
}

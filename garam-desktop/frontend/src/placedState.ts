import { BOT_STATUS, type StatusTone } from "@garam/design/lib/bot-status";

import { type Availability, AvailabilityStatus } from "./hub";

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
}: Availability): keyof typeof BOT_STATUS {
  if (status === AvailabilityStatus.StatusTrue) return "working";
  if (status === AvailabilityStatus.StatusFalse) {
    if (reason === "BotInvalid") return "setupFailed";
    if (reason === "Stopped" || reason === "DiskFull") return "stopped";
    if (STARTING.has(reason)) return "starting";
    return "notResponding";
  }
  if (reason === "PlaceUnreachable") return "placeOffline";
  if (reason === "NotReported") return "noReport";
  return "notResponding";
}

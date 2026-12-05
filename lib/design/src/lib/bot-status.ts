/**
 * What a status means; the colour follows from it and never alone.
 * `accent` is the brand indigo, for work under way.
 */
export type StatusTone =
  "ok" | "warn" | "danger" | "info" | "accent" | "neutral";

/** The one word and colour each state of a bot is shown with. */
export const BOT_STATUS = {
  working: { tone: "ok", label: "Working" },
  starting: { tone: "accent", label: "Starting" },
  notResponding: { tone: "danger", label: "Not responding" },
  setupFailed: { tone: "danger", label: "Setup failed" },
  placeOffline: { tone: "neutral", label: "Place offline" },
  notPlaced: { tone: "neutral", label: "Not placed" },
  stopped: { tone: "neutral", label: "Stopped" },
  noReport: { tone: "neutral", label: "No report yet" },
} as const satisfies Record<string, { tone: StatusTone; label: string }>;

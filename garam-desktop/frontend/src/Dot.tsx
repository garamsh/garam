import type { Kind } from "./state";

const DOTS: Record<Kind, string> = {
  unresponsive: "bg-danger",
  failed: "bg-danger",
  working: "bg-ok",
  ready: "bg-ok",
  pausing: "bg-info",
  starting: "bg-warn",
  notReady: "bg-warn",
  paused: "border-2 border-muted-foreground",
  notRunning: "border-2 border-muted-foreground",
  unreported: "border-2 border-muted-foreground",
};

// The colour of a state, beside the word that says it.
export function Dot({ kind }: { kind: Kind }) {
  return (
    <span
      aria-hidden
      className={`size-2.5 shrink-0 rounded-full ${DOTS[kind]}`}
    />
  );
}

import { StatusMark } from "@garam/design/components/status-mark";

import type { Kind } from "./state";

const DOTS: Record<Exclude<Kind, "working" | "unreported">, string> = {
  unresponsive: "bg-danger",
  failed: "bg-danger",
  ready: "bg-ok",
  pausing: "bg-info",
  starting: "bg-warn",
  notReady: "bg-warn",
  paused: "border-2 border-muted-foreground",
  notRunning: "border-2 border-muted-foreground",
};

// The mark of a state, beside the word that says it: a colour, and a
// turning ring while the bot works. A bot nothing has reported on has
// none.
export function Dot({ kind }: { kind: Kind }) {
  if (kind === "unreported") return null;
  if (kind === "working") {
    return (
      <span aria-hidden className="flex shrink-0">
        <StatusMark kind="bot" status="working" label="" />
      </span>
    );
  }
  return (
    <span
      aria-hidden
      className={`size-2.5 shrink-0 rounded-full ${DOTS[kind]}`}
    />
  );
}

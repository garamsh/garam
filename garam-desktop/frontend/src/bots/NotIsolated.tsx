import { Badge } from "@garam/design/ui/badge";
import { useCallback } from "react";

import { type Core, ListingState } from "../core/place";
import { useT } from "../i18n";
import { useBotsHere } from "../lib/platform";
import { usePolled } from "../lib/usePolled";

const EVERY_MS = 5_000;
const NONE: ReadonlySet<string> = new Set();

// The bots of this PC that the daemon says run without isolation, by the
// name the place knows them by.
export function useUnisolated(
  core: Pick<Core, "daemonStatus">,
): ReadonlySet<string> {
  // A computer that runs no bot has no daemon to ask.
  const botsHere = useBotsHere();
  const read = useCallback(async () => {
    if (!botsHere) return NONE;
    const listing = await core.daemonStatus();
    // A daemon that does not answer leaves the marks as they were.
    if (listing.state !== ListingState.ListingRead) {
      throw new Error("the daemon did not answer");
    }
    return new Set(listing.status.unisolated ?? []);
  }, [core, botsHere]);
  return usePolled(read, EVERY_MS).data ?? NONE;
}

// What a bot without isolation is marked with wherever its name stands at
// this PC (ADR-0451 decision 19).
export function NotIsolated() {
  const t = useT();
  return (
    <Badge variant="outline" className="border-danger/50 text-danger">
      {t("unisolate.mark")}
    </Badge>
  );
}

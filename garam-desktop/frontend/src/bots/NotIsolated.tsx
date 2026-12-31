import { Badge } from "@garam/design/ui/badge";
import { useCallback } from "react";

import type { Core } from "../core/place";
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
  const read = useCallback(
    async () =>
      botsHere
        ? new Set((await core.daemonStatus()).status?.unisolated ?? [])
        : NONE,
    [core, botsHere],
  );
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

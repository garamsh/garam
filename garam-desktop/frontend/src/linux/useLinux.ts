import { useCallback, useMemo } from "react";

import type { LinuxPort, Status } from "../core/linux";
import { usePlatform } from "../lib/platform";
import { usePolled } from "../lib/usePolled";

// Whether this computer is a Mac whose bots work in a separate space,
// set up or not.
export function useHasLinux(): boolean {
  const { os, botsApart, noBots } = usePlatform();
  return os === "darwin" && (!!botsApart || noBots === "notSetUp");
}

// How often the space is asked how far it is.
const EVERY_MS = 1000;

export function useStatus(port: LinuxPort) {
  const read = useCallback(() => port.status(), [port]);
  const { data, refresh } = usePolled<Status>(read, EVERY_MS);
  return useMemo(() => ({ status: data, refresh }), [data, refresh]);
}

// Logs what a press was refused for: the state read next says it to the
// person.
export function press(asked: Promise<unknown>, then?: () => void) {
  asked
    .catch((error: unknown) => console.error("garam's Linux", error))
    .finally(then);
}

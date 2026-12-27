import { useCallback } from "react";

import type { CoworkCore } from "../core/coworkCore";
import { usePolled } from "../lib/usePolled";

const open = async () => ({ locked: "", damaged: "" });

// Why the person's own Cowork takes no writing, for the screens beside it
// that read from it: the code, empty where it is open. `known` is false
// until the core has answered.
export function useOwnLock(core: CoworkCore | undefined) {
  const read = useCallback(
    () => (core ? core.coworkSpace("").pages.notices() : open()),
    [core],
  );
  const { data, failure } = usePolled(read);
  return { locked: data?.locked ?? "", known: !!data || !!failure };
}

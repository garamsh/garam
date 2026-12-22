import { useEffect, useState } from "react";

import {
  accountNow,
  keepCowork,
  keepOwnCowork,
  organizationsHold,
  strandedCowork,
  type Written,
} from "./Cowork";
import type { Core } from "./place";
import { UnsavedDialog } from "./UnsavedDialog";

// Closing the app writes what Cowork still holds, and asks only where
// that cannot be kept. A signalled quit asks nothing.
export function CloseGuard({ core }: { core: Core }) {
  const [asking, setAsking] = useState<Written[]>();
  const ask = async (quiet: boolean) => {
    // The person's own writing needs nobody to say who is signed in, and
    // nor does closing where no organization's is unkept.
    const own = keepOwnCowork(core);
    const account = organizationsHold(core)
      ? await accountNow(core)
      : undefined;
    const kept = await Promise.all([own, keepCowork(core, account, true)]);
    if (kept.every(Boolean) || quiet) return core.close();
    setAsking(strandedCowork(core, account));
  };
  useEffect(
    () =>
      core.onClosing((quiet) => {
        void core.closingHeard();
        if (quiet) setAsking(undefined);
        void ask(quiet);
      }),
    [core],
  );
  return (
    <UnsavedDialog
      open={!!asking}
      about="shell.unsaved.about"
      goLabel="shell.unsaved.close"
      written={asking ?? []}
      copy={core.copy}
      stay={() => {
        setAsking(undefined);
        void core.closingStay();
      }}
      go={() => void core.close()}
      discarded={() => void ask(false)}
    />
  );
}

import { useEffect, useState } from "react";

import { accountNow, keepCowork, strandedCowork, type Written } from "./Cowork";
import type { Core } from "./place";
import { UnsavedDialog } from "./UnsavedDialog";

// Closing the app writes what Cowork still holds, and asks only where
// that cannot be kept. A signalled quit asks nothing.
export function CloseGuard({ core }: { core: Core }) {
  const [asking, setAsking] = useState<Written[]>();
  const ask = async (quiet: boolean) => {
    const account = await accountNow(core);
    const all = await keepCowork(core, account);
    if (all || quiet) return core.close();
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

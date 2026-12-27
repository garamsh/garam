import { useEffect, useState } from "react";

import {
  accountNow,
  keepCowork,
  keepOwnCowork,
  noteCowork,
  organizationsHold,
  strandedCowork,
  type Written,
} from "../cowork/coworkKept";
import type { Core } from "../core/place";
import { UnsavedDialog } from "./UnsavedDialog";

// Writes what Cowork still holds, and says whether all of it is kept:
// written, or left in the store of unsaved writing (ADR-0455).
export const writeAll = async (core: Core) => {
  // The person's own writing needs nobody to say who is signed in, and
  // nor does closing where no organization's is unkept.
  const own = keepOwnCowork(core);
  const account = organizationsHold(core) ? await accountNow(core) : undefined;
  const kept = await Promise.all([own, keepCowork(core, account, true)]);
  return kept.every(Boolean) || noteCowork(core, account);
};

// What of it cannot be kept.
export const stranded = async (core: Core) =>
  strandedCowork(
    core,
    organizationsHold(core) ? await accountNow(core) : undefined,
  );

// Closing the app writes what Cowork still holds, and asks only where
// that cannot be kept. A signalled quit asks nothing.
export function CloseGuard({ core }: { core: Core }) {
  const [asking, setAsking] = useState<Written[]>();
  const ask = async (quiet: boolean) => {
    if ((await writeAll(core)) || quiet) return core.close();
    setAsking(await stranded(core));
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

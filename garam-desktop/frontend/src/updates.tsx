import { createContext, useContext, useEffect, useState } from "react";
import type { ReactNode } from "react";

import type { HubCore, Update } from "./hub";
import { message } from "./message";
import { useStored } from "./stored";

// Whether the app asks garam.sh for a newer release, kept across runs.
// On until the person turns it off.
function useChecksForUpdates() {
  return useStored("check-updates", (stored) => stored !== false);
}

// What a check found, the check in flight, or why it failed.
export type Checked =
  | { state: "checking" }
  | { state: "found"; update: Update }
  | { state: "failed"; reason: string };

// check runs a check now, and again each time `again` changes; with no
// permission it asks nothing.
function useUpdateCheck(
  core: Pick<HubCore, "checkUpdate">,
  allowed: boolean,
  again = 0,
): Checked | undefined {
  const [checked, setChecked] = useState<{ for: string; at: Checked }>();
  const key = `${allowed}:${again}`;
  useEffect(() => {
    if (!allowed) return;
    let current = true;
    core.checkUpdate().then(
      (update) =>
        current && setChecked({ for: key, at: { state: "found", update } }),
      (error) =>
        current &&
        setChecked({
          for: key,
          at: { state: "failed", reason: message(error) },
        }),
    );
    return () => {
      current = false;
    };
  }, [core, allowed, key]);
  if (!allowed) return undefined;
  return checked?.for === key ? checked.at : { state: "checking" };
}

// What the app knows of updates, read by the bar and by Settings › This
// PC › Advanced from the one check the app makes.
type Updates = {
  checks: boolean;
  setChecks: (on: boolean) => void;
  checked: Checked | undefined;
  checkNow: () => void;
};

const UpdatesContext = createContext<Updates | undefined>(undefined);

// Updates makes the app's one check, and runs it again on request.
export function UpdatesProvider({
  core,
  children,
}: {
  core: Pick<HubCore, "checkUpdate">;
  children: ReactNode;
}) {
  const [checks, set] = useChecksForUpdates();
  const [again, setAgain] = useState(0);
  const checked = useUpdateCheck(core, checks, again);
  const value: Updates = {
    checks,
    setChecks: (on) => set(() => on),
    checked,
    checkNow: () => setAgain((n) => n + 1),
  };
  return (
    <UpdatesContext.Provider value={value}>{children}</UpdatesContext.Provider>
  );
}

export function useUpdates(): Updates {
  const value = useContext(UpdatesContext);
  if (!value) throw new Error("useUpdates needs an UpdatesProvider");
  return value;
}

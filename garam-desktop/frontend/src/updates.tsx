import { createContext, useContext, useEffect, useState } from "react";
import type { ReactNode } from "react";

import type { HubCore, PreparedUpdate, Update } from "./hub";
import { useT } from "./i18n";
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
  const t = useT();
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
          at: { state: "failed", reason: message(error, t) },
        }),
    );
    return () => {
      current = false;
    };
  }, [core, allowed, key]);
  if (!allowed) return undefined;
  return checked?.for === key ? checked.at : { state: "checking" };
}

// Where the app brings its own update, how that stands.
export type Prepared =
  | { state: "preparing" }
  | { state: "done"; update: PreparedUpdate }
  | { state: "failed"; reason: string };

type UpdateCore = Pick<
  HubCore,
  | "checkUpdate"
  | "prepareUpdate"
  | "turnOnUpdate"
  | "wentBackFrom"
  | "tryUpdateAgain"
>;

// The version that did not start on this PC, so that the one before runs.
export type WentBack = {
  from: string;
  // The next start tries it again.
  again: boolean;
  // Why asking for that failed.
  failed?: string;
};

type WentBackNow = {
  // Undefined where no version failed.
  wentBack: WentBack | undefined;
  tryAgain: () => void;
  // The person closed the notice of this version, in this run or before.
  wentBackClosed: boolean;
  closeWentBack: () => void;
};

// Asks the launcher once. It is no request to garam.sh, and so is made
// whether or not the person lets the app look for updates.
function useWentBack(core: UpdateCore): WentBackNow {
  const t = useT();
  const [back, setBack] = useState<WentBack>();
  const [closed, setClosed] = useStored("went-back-closed", (stored) =>
    typeof stored === "string" ? stored : "",
  );
  // The version whose notice is closed for this run alone: one that is
  // tried again and fails again is told of anew.
  const [hidden, setHidden] = useState<string>();
  useEffect(() => {
    let current = true;
    core.wentBackFrom().then(
      (from) => current && from && setBack({ from, again: false }),
      (error) => console.error("the launcher does not answer", error),
    );
    return () => {
      current = false;
    };
  }, [core]);
  const tryAgain = () => {
    if (!back) return;
    core.tryUpdateAgain(back.from).then(
      () => {
        setBack({ from: back.from, again: true });
        if (closed === back.from) setHidden(back.from);
        setClosed(() => "");
      },
      (error) =>
        setBack({ from: back.from, again: false, failed: message(error, t) }),
    );
  };
  return {
    wentBack: back,
    tryAgain,
    wentBackClosed: !!back && [closed, hidden].includes(back.from),
    closeWentBack: () => {
      if (!back) return;
      setHidden(back.from);
      if (!back.again) setClosed(() => back.from);
    },
  };
}

// Has the core bring the version a check found, once for each check. It
// says nothing before it has ended.
function usePreparedUpdate(
  core: UpdateCore,
  checked: Checked | undefined,
): [Prepared | undefined, (update: PreparedUpdate) => void] {
  const t = useT();
  const [prepared, setPrepared] = useState<{ for: Update; at: Prepared }>();
  const found = checked?.state === "found" ? checked.update : undefined;
  const wanted = found?.available && found.inApp ? found : undefined;
  useEffect(() => {
    if (!wanted) return;
    let current = true;
    const ends = (at: Prepared) => {
      if (current) setPrepared({ for: wanted, at });
    };
    core.prepareUpdate().then(
      (update) => ends({ state: "done", update }),
      (error) => ends({ state: "failed", reason: message(error, t) }),
    );
    return () => {
      current = false;
    };
  }, [core, wanted]);
  const change = (update: PreparedUpdate) =>
    wanted && setPrepared({ for: wanted, at: { state: "done", update } });
  if (!wanted) return [undefined, change];
  return [
    prepared?.for === wanted ? prepared.at : { state: "preparing" },
    change,
  ];
}

// What the app knows of updates, read by the bar and by Settings › This
// PC › Advanced from the one check the app makes.
type Updates = {
  checks: boolean;
  setChecks: (on: boolean) => void;
  checked: Checked | undefined;
  checkNow: () => void;
  // Undefined where the app does not bring its own update.
  prepared: Prepared | undefined;
  // Turns the version that was prepared on, for the app's next start.
  turnOn: () => void;
  // Why turning it on failed.
  turnOnFailed: string | undefined;
} & WentBackNow;

const UpdatesContext = createContext<Updates | undefined>(undefined);

// Updates makes the app's one check, and runs it again on request.
export function UpdatesProvider({
  core,
  children,
}: {
  core: UpdateCore;
  children: ReactNode;
}) {
  const t = useT();
  const [checks, set] = useChecksForUpdates();
  const [again, setAgain] = useState(0);
  const checked = useUpdateCheck(core, checks, again);
  const [prepared, setPrepared] = usePreparedUpdate(core, checked);
  const wentBack = useWentBack(core);
  const [failed, setFailed] = useState<{ of: Prepared; reason: string }>();
  const turnOn = () => {
    if (prepared?.state !== "done") return;
    const { update } = prepared;
    core.turnOnUpdate(update.version).then(
      () => setPrepared({ ...update, turnedOn: true }),
      (error) => setFailed({ of: prepared, reason: message(error, t) }),
    );
  };
  const value: Updates = {
    checks,
    setChecks: (on) => set(() => on),
    checked,
    checkNow: () => setAgain((n) => n + 1),
    prepared,
    turnOn,
    turnOnFailed: failed?.of === prepared ? failed?.reason : undefined,
    ...wentBack,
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

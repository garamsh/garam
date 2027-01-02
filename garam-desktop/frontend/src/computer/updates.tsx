import { createContext, useContext, useEffect, useState } from "react";
import type { ReactNode } from "react";

import type { HubCore, PreparedUpdate, Update } from "../core/hub";
import { useT } from "../i18n";
import { message } from "../lib/message";
import { useStored } from "../lib/stored";
import { useVersionChange } from "./VersionChange";

// Whether the app asks garam.sh for a newer release, kept across runs.
// On until the person turns it off.
function useChecksForUpdates() {
  return useStored("check-updates", (stored) => stored !== false);
}

// What a check found, the check in flight, or what it failed with, which
// a screen words in the language it is read in.
export type Checked =
  | { state: "checking" }
  | { state: "found"; update: Update }
  | { state: "failed"; error: unknown };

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
      (error) => {
        console.error("the check for a newer version failed", error);
        if (current) setChecked({ for: key, at: { state: "failed", error } });
      },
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
  | "runningVersion"
  | "checkUpdate"
  | "prepareUpdate"
  | "wentBackFrom"
  | "tryUpdateAgain"
  | "daemonWentBackFrom"
  | "tryDaemonAgain"
  | "onDaemonChanged"
>;

// The version that did not start on this PC, so that the one before runs.
export type WentBack = {
  from: string;
  // It was asked to run again.
  again: boolean;
  // Why asking for that failed.
  failed?: string;
};

export type WentBackNow = {
  // Undefined where no version failed.
  back: WentBack | undefined;
  tryAgain: () => void;
  // The person closed the notice of this version, in this run or before.
  closed: boolean;
  close: () => void;
};

// Asks the launcher once, and again as `follow` says that it may answer
// something new. It is no request to garam.sh, and so is made whether or
// not the person lets the app look for updates. `kept` is where a closed
// notice is remembered, and `then` what follows a wish to try again.
function useWentBack(
  read: () => Promise<string>,
  again: (version: string) => Promise<void>,
  kept: string,
  how: { follow?: (changed: () => void) => () => void; then?: typeof ignore },
): WentBackNow {
  const t = useT();
  const { follow, then = ignore } = how;
  const [back, setBack] = useState<WentBack>();
  const [closed, setClosed] = useStored(kept, (stored) =>
    typeof stored === "string" ? stored : "",
  );
  // The version whose notice is closed for this run alone: one that is
  // tried again and fails again is told of anew.
  const [hidden, setHidden] = useState<string>();
  useEffect(() => {
    let current = true;
    const ask = (anew: boolean) =>
      read().then(
        (from) => {
          if (!current || (!anew && !from)) return;
          setBack(from ? { from, again: false } : undefined);
          if (anew) setHidden(undefined);
        },
        (error) => console.error("the launcher does not answer", error),
      );
    void ask(false);
    const off = follow?.(() => void ask(true));
    return () => {
      current = false;
      off?.();
    };
  }, [read, follow]);
  const tryAgain = () => {
    if (!back) return;
    again(back.from).then(
      () => {
        setBack({ from: back.from, again: true });
        if (closed === back.from) setHidden(back.from);
        setClosed(() => "");
        then(back.from);
      },
      (error) =>
        setBack({ from: back.from, again: false, failed: message(error, t) }),
    );
  };
  return {
    back,
    tryAgain,
    closed: !!back && [closed, hidden].includes(back.from),
    close: () => {
      if (!back) return;
      setHidden(back.from);
      if (!back.again) setClosed(() => back.from);
    },
  };
}

const ignore = (_version: string) => {};

// Has the core bring the version a check found, once for each check. It
// says nothing before it has ended.
function usePreparedUpdate(
  core: UpdateCore,
  checked: Checked | undefined,
): Prepared | undefined {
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
  if (!wanted) return undefined;
  return prepared?.for === wanted ? prepared.at : { state: "preparing" };
}

// What the app knows of updates, read by the bar and by Settings › This
// PC › Advanced from the one check the app makes.
type Updates = {
  // This app's version, empty for a development build and undefined
  // until it is read.
  version: string | undefined;
  checks: boolean;
  setChecks: (on: boolean) => void;
  checked: Checked | undefined;
  checkNow: () => void;
  // Undefined where the app does not bring its own update.
  prepared: Prepared | undefined;
  // The app's version that did not start, and the daemon's.
  app: WentBackNow;
  daemon: WentBackNow;
};

const UpdatesContext = createContext<Updates | undefined>(undefined);

// The version that runs, which the app says of itself: garam.sh is not
// asked, so it is read whether or not the app looks for updates.
function useRunningVersion(core: Pick<HubCore, "runningVersion">) {
  const [version, setVersion] = useState<string>();
  useEffect(() => {
    let current = true;
    core.runningVersion().then(
      (running) => current && setVersion(running),
      (error) => console.error("the version was not read", error),
    );
    return () => {
      current = false;
    };
  }, [core]);
  return version;
}

// Updates makes the app's one check, and runs it again on request.
export function UpdatesProvider({
  core,
  children,
}: {
  core: UpdateCore;
  children: ReactNode;
}) {
  const { change } = useVersionChange();
  const version = useRunningVersion(core);
  const [checks, set] = useChecksForUpdates();
  const [again, setAgain] = useState(0);
  const checked = useUpdateCheck(core, checks, again);
  const prepared = usePreparedUpdate(core, checked);
  const app = useWentBack(
    core.wentBackFrom,
    core.tryUpdateAgain,
    "went-back-closed",
    { then: change },
  );
  const daemon = useWentBack(
    core.daemonWentBackFrom,
    core.tryDaemonAgain,
    "daemon-went-back-closed",
    { follow: core.onDaemonChanged },
  );
  const value: Updates = {
    version,
    checks,
    setChecks: (on) => set(() => on),
    checked,
    checkNow: () => setAgain((n) => n + 1),
    prepared,
    app,
    daemon,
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

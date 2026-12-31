import { useCallback, useSyncExternalStore } from "react";

import type { Core } from "../core/place";

// How long an answer is taken for true: garam opens and closes remote use
// while the app runs, and may not have answered the last time.
export const OFFER_ASKED_EVERY_MS = 5 * 60 * 1000;

type Remote = NonNullable<Core["remote"]>;

interface Asker {
  offered?: boolean;
  hearers: Set<() => void>;
  stop: () => void;
}

// One asker for each core, however many screens read its answer.
const askers = new WeakMap<Remote, Asker>();

function asker(remote: Remote): Asker {
  const running = askers.get(remote);
  if (running) return running;
  const held: Asker = { hearers: new Set(), stop: () => {} };
  askers.set(remote, held);
  const say = (yes: boolean) => {
    held.offered = yes;
    for (const hear of held.hearers) hear();
  };
  // An answer to an earlier question than the last says nothing: it may
  // be of an account that signed out.
  let asked = 0;
  const ask = () => {
    const mine = ++asked;
    void remote.offered().then(
      (yes) => mine === asked && say(yes),
      () => mine === asked && say(false),
    );
  };
  ask();
  const timer = setInterval(ask, OFFER_ASKED_EVERY_MS);
  const off = remote.onAccount?.(() => {
    say(false);
    ask();
  });
  held.stop = () => {
    asked++;
    clearInterval(timer);
    off?.();
    askers.delete(remote);
  };
  return held;
}

// Whether remote use is shown to who is signed in. Until the core says
// yes, and whenever it says anything else or nothing, it is not;
// undefined while the first answer is waited for.
export function useRemoteOffered(remote: Core["remote"]) {
  const subscribe = useCallback(
    (hear: () => void) => {
      if (!remote) return () => {};
      const held = asker(remote);
      held.hearers.add(hear);
      return () => {
        held.hearers.delete(hear);
        if (!held.hearers.size) held.stop();
      };
    },
    [remote],
  );
  return useSyncExternalStore(
    subscribe,
    () => remote && askers.get(remote)?.offered,
  );
}

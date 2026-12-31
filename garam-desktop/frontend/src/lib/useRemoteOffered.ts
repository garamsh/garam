import { useEffect, useState } from "react";

import type { Core } from "../core/place";

// How long an answer is taken for true: garam opens and closes remote use
// while the app runs, and may not have answered the last time.
export const OFFER_ASKED_EVERY_MS = 5 * 60 * 1000;

// Whether garam offers remote use to who is signed in. Until it says yes,
// and whenever it says anything else or nothing, it does not; undefined
// while the first answer is waited for.
export function useRemoteOffered(remote: Core["remote"]) {
  const [offered, setOffered] = useState<boolean>();
  useEffect(() => {
    if (!remote) return;
    // An answer to an earlier question than the last says nothing: it may
    // be of an account that signed out.
    let asked = 0;
    const ask = () => {
      const mine = ++asked;
      void remote.offered().then(
        (yes) => mine === asked && setOffered(yes),
        () => mine === asked && setOffered(false),
      );
    };
    const changed = () => {
      setOffered(false);
      ask();
    };
    ask();
    const timer = setInterval(ask, OFFER_ASKED_EVERY_MS);
    const off = remote.onAccount?.(changed);
    return () => {
      asked++;
      clearInterval(timer);
      off?.();
    };
  }, [remote]);
  return offered;
}

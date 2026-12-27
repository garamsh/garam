import { createContext, useContext, useEffect, useRef, useState } from "react";

// When the PC's daemon last answered the list the window reads over and
// over, absent while it answers none.
export const DaemonAnsweredContext = createContext<number | undefined>(
  undefined,
);

// Makes a read of the daemon as a screen shows, and once more after the
// daemon next answers where it failed: an update starts the daemon anew
// under a window that is already reading it. read must keep its identity
// between renders, set nothing once current says no, and resolve to false
// or reject where it failed.
export function useDaemonRead(
  read: (current: () => boolean) => Promise<unknown>,
) {
  const answered = useContext(DaemonAnsweredContext);
  const failed = useRef(false);
  const [again, setAgain] = useState(0);
  useEffect(() => {
    let current = true;
    failed.current = false;
    const note = (ok: unknown) => {
      if (current && ok === false) failed.current = true;
    };
    read(() => current).then(note, () => note(false));
    return () => {
      current = false;
    };
  }, [read, again]);
  useEffect(() => {
    if (answered === undefined || !failed.current) return;
    failed.current = false;
    setAgain((n) => n + 1);
  }, [answered]);
}

import { useEffect, useRef } from "react";

// How long to wait where garam named no time.
const UNNAMED = 30;

/**
 * Reads again while some of a list is of an organization whose tasks are
 * being moved (ADR-0475), every time the seconds garam named have
 * passed, so the screen fills by itself once the move is over.
 */
export function useRetryAfter(
  unread: readonly { why: string; retryAfter?: number }[] | undefined,
  reload: () => unknown,
) {
  const waits = (unread ?? [])
    .filter((one) => one.why === "moving")
    .map((one) => one.retryAfter || UNNAMED);
  const wait = waits.length > 0 ? Math.min(...waits) : 0;
  const latest = useRef(reload);
  useEffect(() => {
    latest.current = reload;
  }, [reload]);
  useEffect(() => {
    if (wait === 0) return;
    const every = setInterval(() => void latest.current(), wait * 1000);
    return () => clearInterval(every);
  }, [wait]);
}

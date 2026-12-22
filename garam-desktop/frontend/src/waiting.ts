import { useEffect, useState } from "react";

import type { Core } from "./place";
import { answeredInTime, TASK_CHANGED, type TaskCalls } from "./tasks";

// How long after one answer the platform is asked again: the count is
// a hint beside the menu, not a live feed.
const REFRESH_MS = 30_000;

// How many open items wait on the work boards of the organization's
// products (ADR-0266); zero for this PC only, or while the platform
// does not answer.
export function useWaitingCount(
  core: Pick<Core, "orgProducts">,
  org: string | undefined,
) {
  const [count, setCount] = useState(0);
  useEffect(() => {
    if (!org) {
      setCount(0);
      return;
    }
    let current = true;
    let next: ReturnType<typeof setTimeout>;
    const again = () => {
      core
        .orgProducts(org)
        .then(
          (products) =>
            current &&
            setCount(products.reduce((sum, one) => sum + one.openItems, 0)),
          () => current && setCount(0),
        )
        .finally(() => {
          if (current) next = setTimeout(again, REFRESH_MS);
        });
    };
    again();
    return () => {
      current = false;
      clearTimeout(next);
    };
  }, [core, org]);
  return count;
}

// How many tasks wait for the person in every space (ADR-0377's
// `counts.yours`); zero where no tasks are kept or none was read. It is
// read again as `shown` changes, which is as the person leaves a task,
// and as soon as one is answered or moved.
export function useYoursCount(
  calls: TaskCalls | undefined,
  shown: string | undefined,
) {
  const [count, setCount] = useState(0);
  // Counted up to read at once.
  const [asked, setAsked] = useState(0);
  useEffect(() => {
    const read = () => setAsked((n) => n + 1);
    addEventListener(TASK_CHANGED, read);
    return () => removeEventListener(TASK_CHANGED, read);
  }, []);
  useEffect(() => {
    if (!calls) return;
    let current = true;
    let next: ReturnType<typeof setTimeout>;
    const again = () => {
      answeredInTime(calls.inbox())
        .then(
          (list) => current && setCount(list.counts.yours),
          () => current && setCount(0),
        )
        .finally(() => {
          if (current) next = setTimeout(again, REFRESH_MS);
        });
    };
    again();
    return () => {
      current = false;
      clearTimeout(next);
    };
  }, [calls, shown, asked]);
  return count;
}

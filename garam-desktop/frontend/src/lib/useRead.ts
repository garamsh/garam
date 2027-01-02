import { type HeldAbout, useHeldRead } from "@garam/design/hooks/use-held";
import { useCallback, useEffect, useState } from "react";

import { codeOf, message } from "./message";

// Reads from the core once, and again when asked to: for what garam.sh
// answers, which is not polled. read must keep its identity between
// renders. Where `held` says what it is, a screen come back to draws
// what was read before while it reads again.
export function useRead<T>(read: () => Promise<T>, held?: HeldAbout) {
  const [kept, hold, drop] = useHeldRead<{ data: T }>(held);
  // Absent until the core answers.
  const [data, setData] = useState<T>();
  const [failed, setFailed] = useState<{ failure: string; code?: string }>();
  const [asked, setAsked] = useState(0);
  // biome-ignore lint/correctness/useExhaustiveDependencies: asked makes the read run again
  useEffect(() => {
    let current = true;
    read().then(
      (answer) => {
        if (!current) return;
        setData(() => answer);
        setFailed(undefined);
        hold({ data: answer });
      },
      (error) => {
        if (!current) return;
        // The account may have lost what was held.
        drop();
        setFailed({ failure: message(error), code: codeOf(error)?.code });
      },
    );
    return () => {
      current = false;
    };
  }, [read, asked, hold, drop]);
  const refresh = useCallback(() => setAsked((n) => n + 1), []);
  return {
    data: data ?? kept?.data,
    failure: failed?.failure,
    // The code of the failure, where the core gave it one.
    code: failed?.code,
    refresh,
  };
}

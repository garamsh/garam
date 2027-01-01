import { useCallback, useEffect, useState } from "react";

import { message } from "./message";

// Reads from the core once, and again when asked to: for what garam.sh
// answers, which is not polled. read must keep its identity between
// renders.
export function useRead<T>(read: () => Promise<T>) {
  // Absent until the core answers.
  const [data, setData] = useState<T>();
  const [failure, setFailure] = useState<string>();
  const [asked, setAsked] = useState(0);
  // biome-ignore lint/correctness/useExhaustiveDependencies: asked makes the read run again
  useEffect(() => {
    let current = true;
    read().then(
      (answer) => {
        if (!current) return;
        setData(() => answer);
        setFailure(undefined);
      },
      (error) => current && setFailure(message(error)),
    );
    return () => {
      current = false;
    };
  }, [read, asked]);
  const refresh = useCallback(() => setAsked((n) => n + 1), []);
  return { data, failure, refresh };
}

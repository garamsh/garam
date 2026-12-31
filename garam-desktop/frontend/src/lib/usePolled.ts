import { useCallback, useEffect, useState } from "react";

import { message } from "./message";

// How long after one answer the core is asked again, as often as it
// moves the messages on.
const REFRESH_MS = 2_000;

// Reads from the core again and again, keeping the last answer where one
// read fails. read must keep its identity between renders; every is how
// long after one answer it is asked again.
export function usePolled<T>(read: () => Promise<T>, every = REFRESH_MS) {
  // Absent until the core answers.
  const [data, setData] = useState<T>();
  const [failure, setFailure] = useState<string>();
  // Counted up to read at once.
  const [asked, setAsked] = useState(0);
  // Which asking the last answer was of.
  const [answered, setAnswered] = useState(0);

  useEffect(() => {
    let current = true;
    let next: ReturnType<typeof setTimeout>;
    const again = () => {
      read()
        .then(
          (answer) => {
            if (!current) return;
            setData(() => answer);
            setAnswered(asked);
            setFailure(undefined);
          },
          (error) => current && setFailure(message(error)),
        )
        .finally(() => {
          if (current) next = setTimeout(again, every);
        });
    };
    again();
    return () => {
      current = false;
      clearTimeout(next);
    };
  }, [read, every, asked]);

  const refresh = useCallback(() => setAsked((n) => n + 1), []);
  // Nothing was answered since refresh was last called.
  const stale = answered !== asked;
  return { data, failure, refresh, stale };
}

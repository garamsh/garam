import { useCallback, useEffect, useState } from "react";

import { useT } from "../i18n";

import { message } from "./message";

// How long after one answer the core is asked again, as often as it
// moves the messages on.
const REFRESH_MS = 2_000;

// Reads from the core again and again, keeping the last answer where one
// read fails. read must keep its identity between renders; every is how
// long after one answer it is asked again.
export function usePolled<T>(read: () => Promise<T>, every = REFRESH_MS) {
  const t = useT();
  // Absent until the core answers.
  const [data, setData] = useState<T>();
  const [failed, setFailed] = useState<{ error: unknown }>();
  // Counted up to read at once.
  const [asked, setAsked] = useState(0);

  useEffect(() => {
    let current = true;
    let next: ReturnType<typeof setTimeout>;
    const again = () => {
      read()
        .then(
          (answer) => {
            if (!current) return;
            setData(() => answer);
            setFailed(undefined);
          },
          (error: unknown) => current && setFailed({ error }),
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
  return { data, failure: failed && message(failed.error, t), refresh };
}

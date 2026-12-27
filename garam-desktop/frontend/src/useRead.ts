import { type HeldAbout, useHeld } from "@garam/design/hooks/use-held";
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

// Which signing in the answers kept below are of.
let session = 0;

// Leaves every kept answer behind. The app calls it as the account is
// signed out or another signs in.
export function forgetReads() {
  session += 1;
}

// useRead, with the last answer kept in memory for the account that read
// it, so a screen come back to shows it at once while it is read again. A
// read that fails drops it: what the person may no longer read is not
// left on show.
export function useKeptRead<T>(about: HeldAbout, read: () => Promise<T>) {
  const [kept, keep, drop] = useHeld<T | undefined>(
    { ...about, id: `${session}/${about.id}` },
    undefined,
  );
  const { data, failure, refresh } = useRead(read);
  useEffect(() => {
    if (failure !== undefined) drop();
    else if (data !== undefined) keep(() => data);
  }, [data, failure, keep, drop]);
  return {
    data: failure === undefined ? (data ?? kept) : data,
    failure,
    refresh,
  };
}

import { Button } from "@garam/design/ui/button";
import { Skeleton } from "@garam/design/ui/skeleton";
import { useCallback, useEffect, useState } from "react";

import { Dashboard } from "./Dashboard";
import type { Bot } from "./place";
import { Shell } from "./Shell";
import { clock } from "./state";

// How long after one answer the list is asked for again.
const REFRESH_MS = 5_000;

interface State {
  // The last list read, kept while later reads fail.
  read?: { bots: Bot[]; at: number };
  // Why the latest read failed.
  failure?: string;
  busy: boolean;
}

// The window: the shell holding the dashboard of this PC's Bots.
export function App({ listBots }: { listBots: () => Promise<Bot[]> }) {
  const [state, setState] = useState<State>({ busy: true });
  const [attempt, setAttempt] = useState(0);
  const retry = useCallback(() => setAttempt((n) => n + 1), []);

  useEffect(() => {
    let current = true;
    let next: ReturnType<typeof setTimeout>;
    const read = () => {
      setState((state) => ({ ...state, busy: true }));
      listBots()
        .then(
          (bots) =>
            current &&
            setState({ read: { bots, at: Date.now() }, busy: false }),
          (error: unknown) =>
            current &&
            setState((state) => ({
              ...state,
              failure: error instanceof Error ? error.message : String(error),
              busy: false,
            })),
        )
        .finally(() => {
          if (current) next = setTimeout(read, REFRESH_MS);
        });
    };
    read();
    return () => {
      current = false;
      clearTimeout(next);
    };
  }, [listBots, attempt]);

  return (
    <Shell>
      <Content state={state} retry={retry} />
    </Shell>
  );
}

function Content({
  state: { read, failure, busy },
  retry,
}: {
  state: State;
  retry: () => void;
}) {
  if (!read) {
    if (!failure) return <Loading />;
    return (
      <div className="flex flex-col items-start gap-3 pt-8">
        <h1 className="text-2xl font-bold tracking-tight">
          Couldn’t check the bots on this PC
        </h1>
        <p role="alert" className="text-sm text-muted-foreground">
          {failure}
        </p>
        <Button onClick={retry} disabled={busy}>
          {busy ? "Checking…" : "Try again"}
        </Button>
      </div>
    );
  }
  // A failed read leaves no later one's words on the verdict.
  const checked = failure
    ? `last checked at ${clock(new Date(read.at).toISOString())}`
    : busy
      ? "checking…"
      : "checked just now";
  return (
    <>
      {failure && (
        <p role="alert" className="text-xs text-danger">
          Couldn’t check just now: {failure}
        </p>
      )}
      <Dashboard bots={read.bots} checked={checked} now={Date.now()} />
    </>
  );
}

function Loading() {
  return (
    <div role="status" aria-busy className="flex flex-col gap-4 pt-2">
      <span className="sr-only">Checking the bots on this PC</span>
      <div className="flex items-center gap-4">
        <Skeleton className="size-11 rounded-full" />
        <Skeleton className="h-8 w-64" />
      </div>
      <Skeleton className="h-16 rounded-xl" />
      <Skeleton className="h-16 rounded-xl" />
    </div>
  );
}

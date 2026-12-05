import { Button } from "@garam/design/ui/button";
import { Skeleton } from "@garam/design/ui/skeleton";
import { useCallback, useEffect, useState } from "react";

import { BotScreen } from "./BotScreen";
import { Dashboard } from "./Dashboard";
import type { Bot, Core, Listing } from "./place";
import { NotAdmitted, ServiceDown, Unsupported } from "./PlaceState";
import { Shell } from "./Shell";
import { clock } from "./state";
import { Toast, type Undoable } from "./Toast";

// How long after one answer the list is asked for again.
const REFRESH_MS = 5_000;

const message = (error: unknown) =>
  error instanceof Error ? error.message : String(error);

interface State {
  // The last list read, kept while later reads fail.
  read?: { bots: Bot[]; at: number };
  // Why the daemon answers no list, as the latest read found it.
  blocked?: Exclude<Listing, { state: "read" }>;
  // Why the latest read failed.
  failure?: string;
  busy: boolean;
}

// The window: the shell holding the dashboard of this PC's Bots, or
// the screen of the one opened from it.
export function App({ core }: { core: Core }) {
  const { listBots } = core;
  const [open, setOpen] = useState<string>();
  const [undo, setUndo] = useState<Undoable>();
  const [undoFailure, setUndoFailure] = useState<string>();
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
          (listing) =>
            current &&
            setState(
              listing.state === "read"
                ? { read: { bots: listing.bots, at: Date.now() }, busy: false }
                : { blocked: listing, busy: false },
            ),
          (error: unknown) =>
            current &&
            setState((state) => ({
              ...state,
              blocked: undefined,
              failure: message(error),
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

  const { onOpenBot } = core;
  useEffect(() => onOpenBot(setOpen), [onOpenBot]);

  // A pause leaves for the dashboard, where its row says what follows.
  const paused = (done: Undoable) => {
    setOpen(undefined);
    setUndo(done);
    retry();
  };
  const dismiss = useCallback(() => setUndo(undefined), []);
  const takeBack = (name: string) => {
    setUndo(undefined);
    setUndoFailure(undefined);
    core.start(name).then(retry, (error: unknown) => {
      setUndoFailure(`Couldn’t undo: ${message(error)}`);
    });
  };

  return (
    <Shell>
      {undoFailure && (
        <p role="alert" className="text-xs text-danger">
          {undoFailure}
        </p>
      )}
      <Content
        state={state}
        retry={retry}
        core={core}
        open={open}
        setOpen={setOpen}
        paused={paused}
      />
      {undo && <Toast done={undo} undo={takeBack} dismiss={dismiss} />}
    </Shell>
  );
}

function Content({
  state: { read, blocked, failure, busy },
  retry,
  core,
  open,
  setOpen,
  paused,
}: {
  state: State;
  retry: () => void;
  core: Core;
  open?: string;
  setOpen: (name?: string) => void;
  paused: (done: Undoable) => void;
}) {
  if (blocked) {
    const again = { retry, busy, detail: blocked.detail };
    if (blocked.state === "down") return <ServiceDown {...again} core={core} />;
    if (blocked.state === "notAdmitted")
      return <NotAdmitted {...again} core={core} user={blocked.user} />;
    return <Unsupported {...again} daemonOlder={blocked.daemonOlder} />;
  }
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
      {open === undefined ? (
        <Dashboard
          bots={read.bots}
          checked={checked}
          now={Date.now()}
          open={setOpen}
        />
      ) : (
        <BotScreen
          name={open}
          bot={read.bots.find((bot) => bot.name === open)}
          now={Date.now()}
          core={core}
          back={() => setOpen(undefined)}
          changed={retry}
          paused={paused}
        />
      )}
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

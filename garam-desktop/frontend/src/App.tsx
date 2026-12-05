import { useEffect, useState } from "react";

import type { Bot } from "./place";
import { Shell } from "./Shell";

type State =
  | { kind: "loading" }
  | { kind: "failed"; message: string }
  | { kind: "ready"; bots: Bot[] };

// The window: the shell, holding the place's Bots as a list until the
// dashboard replaces it.
export function App({ listBots }: { listBots: () => Promise<Bot[]> }) {
  const [state, setState] = useState<State>({ kind: "loading" });

  useEffect(() => {
    let current = true;
    listBots().then(
      (bots) => current && setState({ kind: "ready", bots }),
      (error: unknown) =>
        current &&
        setState({
          kind: "failed",
          message: error instanceof Error ? error.message : String(error),
        }),
    );
    return () => {
      current = false;
    };
  }, [listBots]);

  return (
    <Shell>
      <Bots state={state} />
    </Shell>
  );
}

function Bots({ state }: { state: State }) {
  switch (state.kind) {
    case "loading":
      return <p className="text-xs text-muted-foreground">Loading</p>;
    case "failed":
      return (
        <p role="alert" className="text-danger">
          {state.message}
        </p>
      );
    case "ready":
      return (
        <ul aria-label="Bots" className="divide-y rounded-xl border bg-card">
          {state.bots.map((bot) => (
            <li key={bot.name} className="px-4 py-3 font-medium">
              {bot.name}
            </li>
          ))}
        </ul>
      );
  }
}

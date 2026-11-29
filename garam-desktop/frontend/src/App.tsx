import { useEffect, useState } from "react";

import type { Bot } from "./place";

type State =
  | { kind: "loading" }
  | { kind: "failed"; message: string }
  | { kind: "ready"; bots: Bot[] };

// The first scaffold's window: the place's Bots as an unstyled list.
// Layout and styling come from the Designer and the console's design
// system later (ADR-0202 decision 9).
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

  switch (state.kind) {
    case "loading":
      return <p>Loading</p>;
    case "failed":
      return <p role="alert">{state.message}</p>;
    case "ready":
      return (
        <ul aria-label="Bots">
          {state.bots.map((bot) => (
            <li key={bot.name}>{bot.name}</li>
          ))}
        </ul>
      );
  }
}

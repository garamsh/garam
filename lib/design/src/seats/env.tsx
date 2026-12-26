import { createContext, type ReactNode, useContext } from "react";

import type { Word } from "./words";

// What the seats' screens ask of the app that mounts them: its words
// and how it says a failed call. The app gives the same object across
// draws.
export interface SeatsEnv {
  t: (word: Word, values?: Record<string, string>) => string;
  why: (error: unknown) => string;
}

const EnvContext = createContext<SeatsEnv | null>(null);

export function SeatsProvider({
  env,
  children,
}: {
  env: SeatsEnv;
  children: ReactNode;
}) {
  return <EnvContext.Provider value={env}>{children}</EnvContext.Provider>;
}

export function useEnv(): SeatsEnv {
  const env = useContext(EnvContext);
  if (!env) throw new Error("a seat's screen outside SeatsProvider");
  return env;
}

export const useT = () => useEnv().t;

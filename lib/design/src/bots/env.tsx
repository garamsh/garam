import { createContext, type ReactNode, useContext } from "react";

import type { Word } from "./words";

// What the bot screens ask of the app that mounts them: its words. The
// app gives the same object across draws.
export interface BotsEnv {
  t: (word: Word, values?: Record<string, string | number>) => string;
}

const EnvContext = createContext<BotsEnv | null>(null);

export function BotsProvider({
  env,
  children,
}: {
  env: BotsEnv;
  children: ReactNode;
}) {
  return <EnvContext.Provider value={env}>{children}</EnvContext.Provider>;
}

export function useEnv(): BotsEnv {
  const env = useContext(EnvContext);
  if (!env) throw new Error("a bot screen outside BotsProvider");
  return env;
}

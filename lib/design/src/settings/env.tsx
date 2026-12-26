import { createContext, type ReactNode, useContext } from "react";

import type { Word } from "./words";

// What the settings ask of the app that mounts them: its words. The app
// gives the same object across draws.
export interface SettingsEnv {
  t: (word: Word, values?: Record<string, string>) => string;
}

const EnvContext = createContext<SettingsEnv | null>(null);

export function SettingsProvider({
  env,
  children,
}: {
  env: SettingsEnv;
  children: ReactNode;
}) {
  return <EnvContext.Provider value={env}>{children}</EnvContext.Provider>;
}

export function useEnv(): SettingsEnv {
  const env = useContext(EnvContext);
  if (!env) throw new Error("the settings outside SettingsProvider");
  return env;
}

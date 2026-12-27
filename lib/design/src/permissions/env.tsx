import { createContext, type ReactNode, useContext } from "react";

import type { Word } from "./words";

// What the permissions screens ask of the app that mounts them. The app
// gives the same object across draws.
export interface PermissionsEnv {
  t: (word: Word, values?: Record<string, string>) => string;
  // A failed call in the app's words.
  why: (error: unknown) => string;
}

const EnvContext = createContext<PermissionsEnv | null>(null);

export function PermissionsProvider({
  env,
  children,
}: {
  env: PermissionsEnv;
  children: ReactNode;
}) {
  return <EnvContext.Provider value={env}>{children}</EnvContext.Provider>;
}

export function useEnv(): PermissionsEnv {
  const env = useContext(EnvContext);
  if (!env) throw new Error("the permissions outside PermissionsProvider");
  return env;
}

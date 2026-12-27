import { createContext, type ReactNode, useContext } from "react";

import type { Word } from "./words";

// What the permissions screens ask of the app that mounts them. The app
// gives the same object across draws.
export interface PermissionsEnv {
  t: (word: Word, values?: Record<string, string>) => string;
  // What an action, a condition's key or a kind of thing is called; the
  // identifier itself where the app has no word.
  label: (what: "action" | "key" | "kind", id: string) => string;
  // A failed call in the app's words.
  why: (error: unknown) => string;
  // The reader's language, for dates; the browser's where absent.
  locale?: string;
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

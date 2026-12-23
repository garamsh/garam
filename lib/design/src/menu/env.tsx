import {
  type ComponentPropsWithRef,
  type ComponentType,
  createContext,
  type ReactNode,
  useContext,
} from "react";

import type { Word } from "./words";

// What the menu asks of the app that mounts it: its words and, where its
// screens have addresses, how it draws a link to one. The app gives the
// same object across draws.
export interface MenuEnv {
  t: (word: Word, values?: Record<string, string>) => string;
  link?: ComponentType<ComponentPropsWithRef<"a"> & { href: string }>;
}

const EnvContext = createContext<MenuEnv | null>(null);

export function MenuProvider({
  env,
  children,
}: {
  env: MenuEnv;
  children: ReactNode;
}) {
  return <EnvContext.Provider value={env}>{children}</EnvContext.Provider>;
}

export function useEnv(): MenuEnv {
  const env = useContext(EnvContext);
  if (!env) throw new Error("the menu outside MenuProvider");
  return env;
}

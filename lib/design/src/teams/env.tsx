import {
  type ComponentType,
  createContext,
  type ReactNode,
  useContext,
} from "react";

import type { Action } from "./actions";
import type { GiveTaskProps } from "./give-task";
import type { Team } from "./port";
import type { Word } from "./words";

// A seat of a team that waits for a bot, and what can be done with it.
export interface TeamSeat {
  id: string;
  name: string;
  // What it is for and where it stands.
  says: string;
  actions: Action[];
}

// What the Teams screen asks of the app that mounts it besides its port:
// its words, how it says a failed call, and each bot's saved look. The
// app gives the same object across draws.
export interface TeamsEnv {
  t: (word: Word, values?: Record<string, string>) => string;
  why: (error: unknown) => string;
  // The saved look of each bot, by ID; a bot nobody decorated is absent.
  looks: ReadonlyMap<string, string>;
  // What a bot's character is picked from where nobody decorated it, its
  // ID where an app leaves this out.
  seed?: (bot: { id: string; name: string }) => string;
  // Opens what a team may do in the organization, where an app has that.
  access?: (team: Team) => void;
  // Writes a task for someone of a team: the shared window inside the
  // app's Cowork. Absent where the app keeps no tasks.
  giveTask?: ComponentType<GiveTaskProps>;
  // The seats of the organization's (ADR-0394) that no bot is in, where
  // the app reads them: a team's page lists them under its members, in
  // the app's words. `add` is absent for who may not make one.
  seats?: {
    // Said where the seats could not be read.
    failure?: string;
    of: (team: Team) => TeamSeat[];
    add?: { label: string; run: (team: Team) => void };
  };
  // The button that opens the app's menu, where the app has no bar of its
  // own over a narrow screen.
  menu?: ReactNode;
}

const EnvContext = createContext<TeamsEnv | null>(null);

export function TeamsProvider({
  env,
  children,
}: {
  env: TeamsEnv;
  children: ReactNode;
}) {
  return <EnvContext.Provider value={env}>{children}</EnvContext.Provider>;
}

export function useEnv(): TeamsEnv {
  const env = useContext(EnvContext);
  if (!env) throw new Error("a Teams screen outside TeamsProvider");
  return env;
}

export const useT = () => useEnv().t;

import {
  type ComponentType,
  createContext,
  type ReactNode,
  useContext,
} from "react";

import type { Action } from "./actions";
import type { Team } from "./port";
import type { Word } from "./words";

// A seat as a list draws it.
export interface TeamSeat {
  id: string;
  name: string;
  // What it is for.
  job: string;
  // Where it stands, and what else is to be known of it.
  state: string;
  notes: string[];
  // What its ⋯ is called.
  more: string;
  actions: Action[];
  // The step that waits for the person, drawn on the row.
  primary?: { label: string; run: () => void };
}

export interface GiveTaskProps {
  // Who of the team the task may be written for, the first choice
  // first.
  candidates: string[];
  // The button the window opens from; none while it is closed.
  on?: HTMLElement;
  close: () => void;
  // The task was made.
  given: () => void;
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
  // Writes a task for someone of a team, in the window every task is
  // written in. Absent where the app keeps no tasks. It is the same
  // component across draws, which keeps what was written.
  giveTask?: ComponentType<GiveTaskProps>;
  // The seats of the organization's (ADR-0394) that no bot is in, where
  // the app reads them: a team's page lists its own under its members,
  // and those no team holds stand with the people no team holds.
  // `vacant` heads them. `add` is absent for who may not make one.
  seats?: {
    // Said where the seats could not be read.
    failure?: string;
    vacant: (count: number) => string;
    of: (team: Team) => TeamSeat[];
    loose: TeamSeat[];
    add?: { label: string; run: (team?: Team) => void };
  };
  // A team's "Skills" tab, where the app reads them. It is drawn while
  // the other tab shows too, and says how many it lists. `tab` is the
  // same function across draws.
  skills?: (team: Team, counted: (count: number) => void) => ReactNode;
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

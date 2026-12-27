import { type HeldAbout, useHeldRead } from "../hooks/use-held";
import {
  createContext,
  type ReactNode,
  useContext,
  useEffect,
  useState,
} from "react";

import type { Word } from "./words";

// What the skills' screens ask of the app that mounts them. The app
// gives the same object across draws.
export interface SkillsEnv {
  t: (word: Word, values?: Record<string, string>) => string;
  // A failed call in the app's words.
  why: (error: unknown) => string;
  // Whether a step was refused because the page or the version in use
  // changed since it was read.
  stale: (error: unknown) => boolean;
  // A time as the person reads it.
  when: (at: string) => string;
  // Opens an outside address, where the app does not follow links.
  open?: (url: string) => void;
}

const EnvContext = createContext<SkillsEnv | null>(null);

export function SkillsProvider({
  env,
  children,
}: {
  env: SkillsEnv;
  children: ReactNode;
}) {
  return <EnvContext.Provider value={env}>{children}</EnvContext.Provider>;
}

export function useEnv(): SkillsEnv {
  const env = useContext(EnvContext);
  if (!env) throw new Error("the skills outside SkillsProvider");
  return env;
}

// What `load` answers, read again on `reload`. What was read stays
// while it is read again, and where that fails. `load` is the same
// function for as long as it reads the same thing; a new `stamp` reads it
// again too. Where `held` says what it is, the screen come back to draws
// what was read before while it reads again.
export function useRead<T>(
  load: () => Promise<T>,
  stamp?: number,
  held?: HeldAbout,
) {
  const [kept, hold, drop] = useHeldRead<{ data: T }>(held);
  const [read, setRead] = useState<{
    of: unknown;
    data?: T;
    failure?: unknown;
  }>({ of: null });
  const [again, setAgain] = useState(0);
  useEffect(() => {
    let gone = false;
    load().then(
      (data) => {
        if (gone) return;
        setRead({ of: load, data });
        hold({ data });
      },
      (failure: unknown) => {
        if (gone) return;
        drop();
        setRead((was) => ({
          of: load,
          data: was.of === load ? was.data : undefined,
          failure,
        }));
      },
    );
    return () => {
      gone = true;
    };
  }, [load, again, stamp, hold, drop]);
  const mine = read.of === load;
  return {
    data: mine ? read.data : kept?.data,
    failure: mine ? read.failure : undefined,
    reload: () => setAgain((n) => n + 1),
  };
}

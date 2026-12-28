import { createContext, type ReactNode, useContext } from "react";

import type { Word } from "./words";

// What the task screens ask of the app that mounts them besides its
// port. The app gives the same object across draws.
export interface TaskPagesEnv {
  t: (word: Word, values?: Record<string, string>) => string;
  // How a time, and the day a task is due, are written.
  when: (at: string) => string;
  due: (day: string) => string;
  // The app's language as a locale, such as "ko".
  language: string;
  why: (error: unknown) => string;
  // Opens a linked page.
  openLink: (link: string) => void;
  // Asks the reader for a page to link. Absent where no service keeps
  // pages, and then no link is offered.
  pickDocument?: () => Promise<{ link: string; title: string } | undefined>;
  // The button that opens the app's menu, where the app has no bar of its
  // own over a narrow screen.
  menu?: ReactNode;
}

const EnvContext = createContext<TaskPagesEnv | null>(null);

export function TaskPagesProvider({
  env,
  children,
}: {
  env: TaskPagesEnv;
  children: ReactNode;
}) {
  return <EnvContext.Provider value={env}>{children}</EnvContext.Provider>;
}

export function useEnv(): TaskPagesEnv {
  const env = useContext(EnvContext);
  if (!env) throw new Error("a task screen outside TaskPagesProvider");
  return env;
}

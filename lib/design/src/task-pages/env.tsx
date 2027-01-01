import { createContext, type ReactNode, useContext } from "react";

import type { TaskDetail } from "./model";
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
  // A comment's words as the app draws what is written, which loads
  // nothing from outside and opens a link only as the app opens one.
  // Absent, they are shown as they were typed.
  words?: (text: string) => ReactNode;
  // Opens a linked page.
  openLink: (link: string) => void;
  // Asks the reader for a page to link. Absent where no service keeps
  // pages, and then no link is offered.
  pickDocument?: () => Promise<{ link: string; title: string } | undefined>;
  // The button that opens the app's menu, where the app has no bar of its
  // own over a narrow screen.
  menu?: ReactNode;
  // Why a bot of the reader's is not among those an organization's task
  // may be given to, said at the end of that list.
  leftOut?: string;
  // What stands of a bot doing the task for its assignee, and what it
  // asks, where the app draws that. `changed` reads the task again.
  errand?: (task: TaskDetail, changed: () => void) => ReactNode;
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

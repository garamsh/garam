import { createContext, type ReactNode, useContext } from "react";

import type { InboxRow } from "./model";
import type { Word } from "./words";

// What these screens ask of the app that mounts them besides its
// port: its words and clock, and where "open" leads. The app gives the
// same object across draws.
export interface ArrivalsEnv {
  t: (word: Word, values?: Record<string, string>) => string;
  // How a time is written in a list and in a head.
  when: (at: string) => string;
  // A call's failure, said in the app's words.
  why: (error: unknown) => string;
  // Opens a row's task, page or chat, or a linked page.
  open: (row: InboxRow) => void;
  openLink: (link: string) => void;
  /**
   * Opens a link written in a message, where the app's window cannot
   * follow it itself.
   */
  outside?: (url: string) => void;
  // What stands before "open" in the head of a row, such as giving a
  // task to a bot of one's own.
  headActions?: (row: InboxRow) => ReactNode;
  // What the app draws in the answer's place of a row, such as a chat's
  // card or a send that waits, so that nothing is pressed before what
  // goes to whom is read. `answered` reads the lists again. Nothing
  // leaves the place to the row's own buttons.
  answer?: (row: InboxRow, answered: () => void) => ReactNode;
  // What the app draws of a row in place of everything under its head,
  // such as a thread of email. Nothing leaves it to the screen.
  body?: (row: InboxRow, answered: () => void) => ReactNode;
  // The button that opens the app's menu, where the app has no bar of its
  // own over a narrow screen.
  menu?: ReactNode;
}

const EnvContext = createContext<ArrivalsEnv | null>(null);

export function ArrivalsProvider({
  env,
  children,
}: {
  env: ArrivalsEnv;
  children: ReactNode;
}) {
  return <EnvContext.Provider value={env}>{children}</EnvContext.Provider>;
}

export function useEnv(): ArrivalsEnv {
  const env = useContext(EnvContext);
  if (!env) throw new Error("an Inbox screen outside ArrivalsProvider");
  return env;
}

export const useT = () => useEnv().t;

import type { ReactNode } from "react";

import type { Team } from "./port";
import type { Person } from "./use-teams";

// The words of "People and bots". They are apart from the other words
// of the Teams screen, which every app that mounts it must hold.
export type HomeWord =
  | "home.view"
  | "home.view.blocks"
  | "home.view.list"
  | "home.add"
  | "home.add.bot"
  | "home.add.invite"
  | "home.add.team"
  | "home.mine"
  | "home.under"
  | "home.members"
  | "home.skills"
  | "home.message"
  | "home.give";

// One of the account's own bots, and how its page is opened.
export interface MineBot {
  person: Person;
  open: () => void;
}

// What an app gives the Teams screen to draw "People and bots" at its
// top instead of the cards and the list.
export interface Home {
  t: (word: HomeWord, values?: Record<string, string>) => string;
  // Draws the title and the tabs over the blocks, with `action` at the
  // title's end.
  header: (action: ReactNode) => ReactNode;
  // The account's own bots, absent where it has none. `open` opens all
  // of them, with what is done to several at once.
  mine?: { bots: MineBot[]; open: () => void };
  // What "Add" offers beside a team, absent where it may not be done.
  newBot?: () => void;
  invite?: () => void;
  // A team's skills on its page, their heading and button with them.
  // Where an app leaves it out the page shows what `TeamsEnv.skills`
  // draws, under a heading of its own.
  skills?: (team: Team) => ReactNode;
}

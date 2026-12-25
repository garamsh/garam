// What an organization's seats are read and changed by (ADR-0394). Each
// app answers these its own way; who may take a step is the platform's
// answer alone, and its refusal is said where the step was taken.
import type { Choice, SeatRight, SeatTerms } from "./model";

export type SeatState = "open" | "asked" | "applied" | "filled";

export interface Seat {
  id: string;
  state: SeatState;
  // The last version of its terms, which every step names.
  version: number;
  name: string;
  job: string;
  // Whether every member may read the instructions while it is open.
  shown: boolean;
  // Its teams, by GRN, and by name those it or its bot is in and the
  // other is not.
  teams: string[];
  teamsApart: string[];
  bot?: {
    grn: string;
    name: string;
    owner: string;
    acceptedVersion: number;
    declinedVersion?: number;
    // The caller's own, which they may take out.
    mine?: boolean;
  };
  // The live request or application, whom it names, and whether that
  // is the caller.
  request?: { id: string; member: string; version: number; mine?: boolean };
  // What waits for the next bot, where the caller is told.
  waiting?: { tasks: number; messages: number };
  // How many confirmed entries the bot was not given.
  leftOut: number;
}

export interface SeatsPort {
  seats: (org: string) => Promise<Seat[]>;
  // A seat's terms as the caller may read them.
  terms: (org: string, seat: string) => Promise<SeatTerms>;
  rights: (org: string, seat: string) => Promise<SeatRight[]>;
  members: (org: string) => Promise<Choice[]>;
  teams: (org: string) => Promise<Choice[]>;
  // Whether a failed step may have been taken all the same, where the
  // app can tell.
  unanswered?: (error: unknown) => boolean;
  // Whether the account may make seats and take the organization's
  // steps.
  mayKeep: (org: string) => Promise<boolean>;
  create: (
    org: string,
    draft: {
      terms: SeatTerms & { instructions: string };
      teams: string[];
    },
    // A seat that was made whose teams' rights were not all added
    // says so, since asking again would make another.
  ) => Promise<{ teamsFailed: boolean }>;
  // The seat's teams, by GRN, and with them what a team gives its bot.
  // It refuses where either was not done.
  setTeams: (org: string, seat: string, teams: string[]) => Promise<unknown>;
  // A member's own application, for an empty seat at the version read
  // or for one they write the terms of.
  apply: (
    org: string,
    of:
      | { seat: string; version: number }
      | { terms: SeatTerms & { instructions: string } },
  ) => Promise<unknown>;
  withdraw: (org: string, request: string, version: number) => Promise<unknown>;
  changeTerms: (
    org: string,
    seat: string,
    version: number,
    terms: SeatTerms & { instructions: string },
  ) => Promise<unknown>;
  setShown: (org: string, seat: string, shown: boolean) => Promise<unknown>;
  ask: (
    org: string,
    seat: string,
    member: string,
    version: number,
    rights: string[],
  ) => Promise<unknown>;
  takeBack: (org: string, request: string, version: number) => Promise<unknown>;
  approve: (
    org: string,
    request: string,
    version: number,
    rights: string[],
  ) => Promise<unknown>;
  refuse: (org: string, request: string, version: number) => Promise<unknown>;
  // Whether an application is one an app from before the seats made,
  // whose approval gives no rights. It refuses where that cannot be
  // told. Absent where the app knows of no such applications.
  olderApp?: (org: string, seat: Seat) => Promise<boolean>;
  removeBot: (org: string, seat: string, bot: string) => Promise<unknown>;
  // A message to the bot in a seat, which has no chat.
  mail: (org: string, seat: string, body: string) => Promise<unknown>;
  // Names what was read, the bot too where one is in it.
  deleteSeat: (
    org: string,
    seat: string,
    version: number,
    bot?: string,
  ) => Promise<unknown>;
}

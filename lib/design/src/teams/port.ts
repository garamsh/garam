import type { AnsweredLook } from "../lib/bot-look";
// What the Teams screen reads and changes of an organization's teams
// (ADR-0396). Each app answers these its own way; who may change the
// teams is the platform's answer alone.
export interface Team {
  id: string;
  grn: string;
  name: string;
  // The GRN of the team above, empty at the top or where the account may
  // not read it.
  parent: string;
  // What the team does, in one line, where someone wrote it.
  about?: string;
  // Who receives the team's mail, by the address of a member or a bot.
  // The platform names it only to one who may change the team.
  contact?: string;
}

export interface TeamBot {
  id: string;
  name: string;
  // Who registered it, for a bot a person runs.
  owner?: string;
  // How its owner draws it, none where garam answers none.
  look?: AnsweredLook | null;
}

// What a person may change about the teams.
export type TeamAct =
  "create" | "rename" | "move" | "add" | "remove" | "delete";

export interface TeamsPort {
  teams: (org: string) => Promise<Team[]>;
  teamMembers: (org: string, team: string) => Promise<string[]>;
  members: (
    org: string,
  ) => Promise<
    { id: string; name: string; role: string; you: boolean }[] | undefined
  >;
  teamBots: (org: string) => Promise<TeamBot[]>;
  // Whether some of the bots could not be read, where an app reads them
  // from more than one place.
  botsPartly?: (org: string) => Promise<boolean>;
  // What the account may not do, as `create` or `<act>:<team id>`. An
  // app that does not ask, or an answer not had, denies nothing: the
  // platform still decides each change.
  denied?: (org: string, teams: string[]) => Promise<ReadonlySet<string>>;
  // `doing` is the title of the page a bot or a person is at work on,
  // where the platform says it and the viewer may read the page.
  // `label` is what the status's mark is called in place of its word.
  presence: (
    org: string,
  ) => Promise<
    { who: string; status: string; label?: string; doing?: string }[]
  >;
  // What each person is on, by their ID: the title of one task under way
  // that the viewer may read. An app that reads none leaves it out.
  doing?: (org: string) => Promise<ReadonlyMap<string, string>>;
  // The line each of these says of what it does, by ID; one that says
  // none is absent.
  abouts?: (org: string, ids: string[]) => Promise<ReadonlyMap<string, string>>;
  createTeam: (org: string, name: string, parent: string) => Promise<unknown>;
  renameTeam: (org: string, team: string, name: string) => Promise<void>;
  moveTeam: (org: string, team: string, parent: string) => Promise<void>;
  deleteTeam: (org: string, team: string) => Promise<void>;
  addTeamMember: (org: string, team: string, member: string) => Promise<void>;
  removeTeamMember: (
    org: string,
    team: string,
    member: string,
  ) => Promise<void>;
  // Writes to a team at its address. Its contact receives it and
  // answers in the team's name.
  mailTeam: (org: string, team: string, body: string) => Promise<void>;
}

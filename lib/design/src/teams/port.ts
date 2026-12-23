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
}

export interface TeamsPort {
  teams: (org: string) => Promise<Team[]>;
  teamMembers: (org: string, team: string) => Promise<string[]>;
  members: (
    org: string,
  ) => Promise<
    { id: string; name: string; role: string; you: boolean }[] | undefined
  >;
  teamBots: (org: string) => Promise<{ id: string; name: string }[]>;
  presence: (org: string) => Promise<{ who: string; status: string }[]>;
  // What each person is on, by their ID: the title of one task under way
  // that the viewer may read. An app that reads none leaves it out.
  doing?: (org: string) => Promise<ReadonlyMap<string, string>>;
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
}

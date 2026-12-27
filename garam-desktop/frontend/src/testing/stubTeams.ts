import type { TeamCore } from "../core/teamCore";

// An organization with no team, for a test to override.
export const stubTeams: TeamCore = {
  teams: async () => [],
  teamMembers: async () => [],
  teamBots: async () => [],
  abouts: async () => ({}),
  presence: async () => [],
  createTeam: async (_org, name, parent) => ({
    id: name,
    grn: name,
    name,
    parent,
    about: "",
    contact: "",
  }),
  renameTeam: async () => {},
  moveTeam: async () => {},
  deleteTeam: async () => {},
  addTeamMember: async () => {},
  removeTeamMember: async () => {},
  mailTeam: async () => {},
};

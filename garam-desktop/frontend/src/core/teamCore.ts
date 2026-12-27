import { TeamService } from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/app";
import type * as organization from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/organization";

// The page's names for the teams the core answers (ADR-0396).
export type Team = organization.Team;
export type TeamBot = organization.TeamBot;
export type Presence = organization.Presence;

// What the page asks of the core about an organization's teams. Who may
// change them is the platform's answer alone.
export const teamCore = {
  teams: async (org: string) => (await TeamService.Teams(org)) ?? [],
  teamMembers: async (org: string, team: string) =>
    (await TeamService.Members(org, team)) ?? [],
  teamBots: async (org: string) => (await TeamService.Bots(org)) ?? [],
  presence: async (org: string) => (await TeamService.Presence(org)) ?? [],
  abouts: async (org: string, ids: string[]) =>
    (await TeamService.Abouts(org, ids)) ?? {},
  createTeam: async (org: string, name: string, parent: string) =>
    await TeamService.Create(org, name, parent),
  renameTeam: async (org: string, team: string, name: string) => {
    await TeamService.Rename(org, team, name);
  },
  moveTeam: async (org: string, team: string, parent: string) => {
    await TeamService.Move(org, team, parent);
  },
  deleteTeam: async (org: string, team: string) => {
    await TeamService.Delete(org, team);
  },
  addTeamMember: async (org: string, team: string, member: string) => {
    await TeamService.AddMember(org, team, member);
  },
  removeTeamMember: async (org: string, team: string, member: string) => {
    await TeamService.RemoveMember(org, team, member);
  },
  mailTeam: async (org: string, team: string, body: string) => {
    await TeamService.Mail(org, team, body);
  },
};

export type TeamCore = typeof teamCore;

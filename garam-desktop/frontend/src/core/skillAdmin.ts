import {
  OrganizationService,
  SkillAdminService,
  TeamService,
} from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/app";
import type * as organization from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/organization";

// What the page asks of the core about an organization's skills
// (ADR-0429). Who may take a step is the platform's answer alone.
// account is the person the screen shows: a step for another than the
// one signed in is refused.
export const skillAdminCore = {
  list: async (account: string, org: string) =>
    await SkillAdminService.Skills(account, org),
  skill: async (account: string, org: string, skill: string) =>
    await SkillAdminService.Skill(account, org, skill),
  version: async (
    account: string,
    org: string,
    skill: string,
    version: number,
  ) => await SkillAdminService.Version(account, org, skill, version),
  create: async (account: string, org: string, title: string) =>
    await SkillAdminService.Create(account, org, title),
  apply: async (
    account: string,
    org: string,
    skill: string,
    of: organization.SkillApplication,
  ) => {
    await SkillAdminService.Apply(account, org, skill, of);
  },
  change: async (
    account: string,
    org: string,
    skill: string,
    change: organization.SkillChange,
  ) => {
    await SkillAdminService.Change(account, org, skill, change);
  },
  remove: async (account: string, org: string, skill: string) => {
    await SkillAdminService.Remove(account, org, skill);
  },
  waiting: async (account: string, org: string, seat: string) =>
    await SkillAdminService.Waiting(account, org, seat),
  accept: async (
    account: string,
    org: string,
    seat: string,
    skill: string,
    version: number,
  ) => {
    await SkillAdminService.Accept(account, org, seat, skill, version);
  },
  members: async (org: string) =>
    (await OrganizationService.Members(org)) ?? [],
  teams: async (org: string) => (await TeamService.Teams(org)) ?? [],
};

export type SkillCalls = typeof skillAdminCore;

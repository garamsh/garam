import {
  OrganizationService,
  ParticipantService,
  SkillService,
  TeamService,
} from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/app";
import type * as app from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/app";
import type * as organization from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/organization";
import type * as skill from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/skill";

// What the page asks of the core about the person's own skills and
// garam's public list (ADR-0431).
export const skillLibraryCore = {
  public: async () => await SkillService.Public(),
  readPublic: async () => {
    await SkillService.ReadPublic();
  },
  skills: async () => (await SkillService.Skills()) ?? [],
  addPublic: async (of: app.PublicRef, target: skill.Target) => {
    await SkillService.AddPublic(of, target);
  },
  takesPublic: async (account: string) =>
    await SkillService.TakesPublic(account),
  addPublicToOrg: async (
    account: string,
    org: string,
    of: app.PublicRef,
    target: organization.SkillTarget,
  ) => {
    await SkillService.AddPublicToOrg(account, org, of, target);
  },
  preview: async (from: app.Import) => await SkillService.Preview(from),
  addPreviewed: async (
    from: app.Import,
    seen: string,
    target: skill.Target,
  ) => {
    await SkillService.AddPreviewed(from, seen, target);
  },
  create: async (draft: skill.Draft, target: skill.Target) => {
    await SkillService.Create(draft, target);
  },
  edit: async (id: string, draft: skill.Draft) => {
    await SkillService.Edit(id, draft);
  },
  give: async (id: string, target: skill.Target) => {
    await SkillService.Give(id, target);
  },
  takeVersion: async (id: string, seen: string) => {
    await SkillService.TakeVersion(id, seen);
  },
  remove: async (id: string) => {
    await SkillService.Delete(id);
  },
  switch: async (id: string, bot: string, on: boolean) => {
    await SkillService.Switch(id, bot, on);
  },
  switchAll: async (id: string, on: boolean) => {
    await SkillService.SwitchAll(id, on);
  },
  orgReferences: async () => (await SkillService.OrgReferences()) ?? [],
  previewOrg: async (org: string, id: string) =>
    await SkillService.PreviewOrg(org, id),
  addOrg: async (
    account: string,
    org: string,
    id: string,
    seen: string,
    target: skill.Target,
  ) => {
    await SkillService.AddOrg(account, org, id, seen, target);
  },
  takeOrgVersion: async (
    account: string,
    org: string,
    id: string,
    seen: string,
  ) => {
    await SkillService.TakeOrgVersion(account, org, id, seen);
  },
  giveOrg: async (
    account: string,
    org: string,
    id: string,
    target: skill.Target,
  ) => {
    await SkillService.GiveOrg(account, org, id, target);
  },
  removeOrg: async (account: string, org: string, id: string) => {
    await SkillService.RemoveOrg(account, org, id);
  },
  participants: async () => (await ParticipantService.Participants()) ?? [],
  garamSkill: async () => await SkillService.GaramSkill(),
  ownBots: async (ids: string[]) => (await SkillService.OwnBots(ids)) ?? [],
  organizations: async () =>
    (await OrganizationService.Overview()).joined ?? [],
  teams: async (org: string) => (await TeamService.Teams(org)) ?? [],
  teamMembers: async (org: string, team: string) =>
    (await TeamService.Members(org, team)) ?? [],
};

export type LibraryCalls = typeof skillLibraryCore;

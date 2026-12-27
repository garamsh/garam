import { AdministrationService } from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/app";
import type * as administration from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/administration";

// The types of what the administration answers are generated from the
// core's Go types (make -C garam-desktop gen); these are the page's
// names for them.
export type Policy = administration.Policy;
export type Check = administration.Check;
export type Decision = administration.Decision;
export type Computers = administration.Computers;
export type Cluster = administration.Cluster;
export type Bot = administration.Bot;
export type OfferedBot = administration.Registration;
export type BotAccess = administration.BotAccess;
// The organization's access log, read in one call; the list is never null.
export type AccessLog = { entries: BotAccess[] };
export type AuditRecord = administration.AuditRecord;
export type AuditPage = administration.AuditPage;
export type Invitation = administration.Invitation;
export type Invited = administration.Invited;

// What the page asks of the core about the organization an
// administrator reads.
export const administrationCore = {
  policies: async (org: string) =>
    (await AdministrationService.Policies(org)) ?? [],
  checkPermissions: async (org: string, checks: Check[]) =>
    (await AdministrationService.Check(org, checks)) ?? [],
  // One permission rule with its versions, and what a rule can be
  // written from.
  rule: async (org: string, rule: string) =>
    await AdministrationService.Rule(org, rule),
  ruleNames: async (org: string) => await AdministrationService.RuleNames(org),
  // A page of what was done to one rule, newest first (token empty for
  // the first).
  ruleHistory: async (org: string, rule: string, token: string) =>
    await AdministrationService.RuleHistory(org, rule, token),
  // Checks a draft, or asks what it comes to, and stores nothing.
  checkRule: async (org: string, draft: administration.Draft) =>
    await AdministrationService.CheckRule(org, draft),
  tryRule: async (org: string, trial: administration.Trial) =>
    await AdministrationService.TryRule(org, trial),
  createRule: async (org: string, name: string, kind: string, text: string) =>
    await AdministrationService.CreateRule(org, name, kind, text),
  saveRuleVersion: async (
    org: string,
    rule: string,
    kind: string,
    text: string,
  ) => {
    await AdministrationService.SaveRuleVersion(org, rule, kind, text);
  },
  activateRule: async (org: string, rule: string) => {
    await AdministrationService.ActivateRule(org, rule);
  },
  useRuleVersion: async (org: string, rule: string, version: number) => {
    await AdministrationService.UseRuleVersion(org, rule, version);
  },
  deleteRule: async (org: string, rule: string) => {
    await AdministrationService.DeleteRule(org, rule);
  },
  computers: async (org: string) => {
    const read = await AdministrationService.Computers(org);
    return { clusters: read.clusters ?? [], bots: read.bots ?? [] };
  },
  // A bot registration with the SOUL an administrator reads before
  // accepting it.
  orgRegistration: async (org: string, slug: string) =>
    await AdministrationService.Registration(org, slug),
  // Accepts an offer. soulVersion is the version that was read: the
  // organization refuses another.
  approveBot: async (org: string, slug: string, soulVersion: number) =>
    await AdministrationService.ApproveBot(org, slug, soulVersion),
  // Ends a registration, or declines an offer.
  endOrgRegistration: async (org: string, slug: string) => {
    await AdministrationService.EndRegistration(org, slug);
  },
  // Every time a registered bot of the organization was opened, and a
  // page of its audit records (token empty for the first).
  botAccess: async (org: string): Promise<AccessLog> => {
    const log = await AdministrationService.BotAccess(org);
    return { entries: log.entries ?? [] };
  },
  auditRecords: async (org: string, token = "") =>
    await AdministrationService.Audit(org, token),
  // The invitations nobody used, and making or revoking one.
  orgInvitations: async (org: string) =>
    (await AdministrationService.Invitations(org)) ?? [],
  invite: async (org: string, role: string) =>
    await AdministrationService.Invite(org, role),
  revokeInvitation: async (org: string, id: string) => {
    await AdministrationService.Revoke(org, id);
  },
};

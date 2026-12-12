import { AdministrationService } from "../bindings/github.com/garamsh/garam/garam-desktop/internal/app";
import type * as administration from "../bindings/github.com/garamsh/garam/garam-desktop/internal/administration";

// The types of what the administration answers are generated from the
// core's Go types (make -C garam-desktop gen); these are the page's
// names for them.
export type Policy = administration.Policy;
export type Check = administration.Check;
export type Decision = administration.Decision;
export type Computers = administration.Computers;
export type Cluster = administration.Cluster;
export type Bot = administration.Bot;
export type AskedBot = administration.BotRequest;
export type OfferedBot = administration.Registration;
export type BotAccess = administration.BotAccess;
export type UnreadBot = administration.UnreadBot;
// The merged access log; the lists are never null.
export type AccessLog = { entries: BotAccess[]; unread: UnreadBot[] };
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
  computers: async (org: string) => {
    const read = await AdministrationService.Computers(org);
    return { clusters: read.clusters ?? [], bots: read.bots ?? [] };
  },
  // The bots the organization asked its members to create, newest
  // first, and the act of asking one or taking the ask back.
  askedBots: async (org: string) =>
    (await AdministrationService.BotRequests(org)) ?? [],
  askBot: async (org: string, user: string, name: string, soul: string) =>
    await AdministrationService.RequestBot(org, user, name, soul),
  withdrawAskedBot: async (org: string, id: string) =>
    await AdministrationService.WithdrawBotRequest(org, id),
  // The organization's bot registrations in every state, and one with
  // the SOUL an administrator reads before accepting it.
  orgRegistrations: async (org: string) =>
    (await AdministrationService.Registrations(org)) ?? [],
  orgRegistration: async (org: string, slug: string) =>
    await AdministrationService.Registration(org, slug),
  inviteBot: async (org: string, user: string, name: string) =>
    await AdministrationService.InviteBot(org, user, name),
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
    return { entries: log.entries ?? [], unread: log.unread ?? [] };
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

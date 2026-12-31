import { AdministrationService } from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/app";
import type * as administration from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/administration";

// The types of what the administration answers are generated from the
// core's Go types (make -C garam-desktop gen); these are the page's
// names for them.
export type Check = administration.Check;
export type Decision = administration.Decision;
export type Computers = administration.Computers;
export type Cluster = administration.Cluster;
export type Bot = administration.Bot;
export type OfferedBot = administration.Registration;
export type Invitation = administration.Invitation;

// What the page asks of the core about the organization an
// administrator reads.
export const administrationCore = {
  checkPermissions: async (org: string, checks: Check[]) =>
    (await AdministrationService.Check(org, checks)) ?? [],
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
  // The invitations nobody used.
  orgInvitations: async (org: string) =>
    (await AdministrationService.Invitations(org)) ?? [],
};

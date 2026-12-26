import { OrganizationService } from "../bindings/github.com/garamsh/garam/garam-desktop/internal/app";
import { administrationCore } from "./administration";
import { seatAdminCore } from "./seatAdmin";
import { shopCore } from "./shop";
import { teamCore } from "./teamCore";
import type * as organization from "../bindings/github.com/garamsh/garam/garam-desktop/internal/organization";

// The types of what the organizations take and answer are generated
// from the core's Go types (make -C garam-desktop gen); these are the
// page's names for them.
export type Overview = organization.Overview;
export type Joined = organization.Joined;
export type Joinable = organization.Organization;
export type BotUsage = organization.BotUsage;
export type Member = organization.Member;

// What the page asks of the core about the organizations this PC
// joined.
export const organizationCore = {
  ...administrationCore,
  ...shopCore,
  ...teamCore,
  ...seatAdminCore,
  organizations: async () => await OrganizationService.Overview(),
  joinOrganization: async (id: string) => await OrganizationService.Join(id),
  // An empty id is this PC only.
  chooseOrganization: async (id: string) => {
    await OrganizationService.Choose(id);
  },
  leaveOrganization: async (id: string) => {
    await OrganizationService.Leave(id);
  },
  // Leaves on the platform only; leaveOrganization then forgets it on
  // this PC. The last owner is refused.
  leaveMembership: async (id: string) => {
    await OrganizationService.LeaveMembership(id);
  },
  // The signed-in account's role there; empty while the organization
  // does not list it.
  organizationRole: async (id: string) => await OrganizationService.Role(id),
  // The organization as the platform holds it, and the changes to it.
  orgProfile: async (id: string) => await OrganizationService.Profile(id),
  renameOrganization: async (id: string, name: string) => {
    await OrganizationService.Rename(id, name);
  },
  setErrands: async (id: string, on: boolean) => {
    await OrganizationService.SetErrands(id, on);
  },
  // The organization's people with their roles, the signed-in account
  // marked.
  members: async (id: string) => await OrganizationService.Members(id),
  setMemberRole: async (id: string, member: string, role: string) => {
    await OrganizationService.SetMemberRole(id, member, role);
  },
  removeMember: async (id: string, member: string) => {
    await OrganizationService.RemoveMember(id, member);
  },
  transferOwnership: async (id: string, member: string) => {
    await OrganizationService.TransferOwnership(id, member);
  },
  // The organization's month of the default bot cluster.
  botUsage: async (id: string) => await OrganizationService.BotUsage(id),
};

// Whether a role administers the organization. An unlisted role is not
// one.
export const administers = (role: string | undefined) =>
  role === "owner" || role === "admin";

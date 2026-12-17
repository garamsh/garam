import type { Core } from "./place";

// An organization with no permission rule, no cluster and no bot,
// where the person may do nothing, for a test to override.
export const stubAdministration: Pick<
  Core,
  | "policies"
  | "checkPermissions"
  | "computers"
  | "orgRegistrations"
  | "orgRegistration"
  | "approveBot"
  | "endOrgRegistration"
  | "botAccess"
  | "auditRecords"
  | "orgInvitations"
  | "invite"
  | "revokeInvitation"
> = {
  policies: async () => [],
  checkPermissions: async (_org, checks) =>
    checks.map((check) => ({ ...check, decision: "deny" })),
  computers: async () => ({ clusters: [], bots: [] }),
  orgRegistrations: async () => [],
  orgRegistration: async (_org, slug) => registration(slug, "requested"),
  approveBot: async (_org, slug) => registration(slug, "active"),
  endOrgRegistration: async () => {},
  botAccess: async () => ({ entries: [] }),
  auditRecords: async () => ({ records: [], next: "" }),
  orgInvitations: async () => [],
  invite: async (_org, role) => ({
    token: "token",
    role,
    expiresAt: "2026-12-20T09:00:00Z",
  }),
  revokeInvitation: async () => {},
};

const registration = (slug: string, state: string) => ({
  slug,
  name: slug,
  state,
  owner: "",
  ownerName: "",
  soul: "",
  soulVersion: 1,
  isolation: "",
  createdAt: "2026-12-13T09:00:00Z",
});

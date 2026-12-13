import type { Core } from "./place";

// An organization with no permission rule, no cluster and no bot,
// where the person may do nothing, for a test to override.
export const stubAdministration: Pick<
  Core,
  | "policies"
  | "checkPermissions"
  | "computers"
  | "askedBots"
  | "askBot"
  | "withdrawAskedBot"
  | "orgRegistrations"
  | "orgRegistration"
  | "inviteBot"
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
  askedBots: async () => [],
  askBot: async (_org, user, name, soul) => ({
    id: "request",
    name,
    soul,
    person: user,
    personName: "",
    requestedBy: "",
    state: "asked",
    createdAt: "2026-12-13T09:00:00Z",
    expiresAt: "2026-12-20T09:00:00Z",
  }),
  withdrawAskedBot: async (_org, id) => ({
    id,
    name: "",
    soul: "",
    person: "",
    personName: "",
    requestedBy: "",
    state: "withdrawn",
    createdAt: "2026-12-13T09:00:00Z",
    expiresAt: "2026-12-20T09:00:00Z",
  }),
  orgRegistrations: async () => [],
  orgRegistration: async (_org, slug) => registration(slug, "requested"),
  inviteBot: async (_org, _user, name) => registration(name, "invited"),
  approveBot: async (_org, slug) => registration(slug, "active"),
  endOrgRegistration: async () => {},
  botAccess: async () => ({ entries: [], unread: [] }),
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
  startedBy: "member",
  soul: "",
  soulVersion: 1,
  isolation: "",
  runsOn: "",
  createdAt: "2026-12-13T09:00:00Z",
});

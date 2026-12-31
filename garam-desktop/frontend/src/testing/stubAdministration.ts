import type { Core } from "../core/place";

// An organization with no permission rule, no cluster and no bot,
// where the person may do nothing, for a test to override.
export const stubAdministration: Pick<
  Core,
  | "checkPermissions"
  | "computers"
  | "orgRegistration"
  | "approveBot"
  | "endOrgRegistration"
  | "orgInvitations"
> = {
  checkPermissions: async (_org, checks) =>
    checks.map((check) => ({ ...check, decision: "deny" })),
  computers: async () => ({ clusters: [], bots: [] }),
  orgRegistration: async (_org, slug) => registration(slug, "requested"),
  approveBot: async (_org, slug) => registration(slug, "active"),
  endOrgRegistration: async () => {},
  orgInvitations: async () => [],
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

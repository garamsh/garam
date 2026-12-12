import type { Core } from "./place";

// An organization with no permission rule, no cluster and no bot,
// where the person may do nothing, for a test to override.
export const stubAdministration: Pick<
  Core,
  "policies" | "checkPermissions" | "computers"
> = {
  policies: async () => [],
  checkPermissions: async (_org, checks) =>
    checks.map((check) => ({ ...check, decision: "deny" })),
  computers: async () => ({ clusters: [], bots: [] }),
};

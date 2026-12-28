import type { Core } from "../core/place";

// An organization with no permission rule, no cluster and no bot,
// where the person may do nothing, for a test to override.
export const stubAdministration: Pick<
  Core,
  | "policies"
  | "checkPermissions"
  | "rule"
  | "ruleNames"
  | "ruleHistory"
  | "checkRule"
  | "tryRule"
  | "createRule"
  | "saveRuleVersion"
  | "activateRule"
  | "useRuleVersion"
  | "deleteRule"
  | "computers"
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
  rule: async (_org, id) => ({
    policy: {
      id,
      name: id,
      kind: "permit",
      status: "draft",
      version: 1,
      managedBy: "",
      choices: null,
      link: null,
      text: "",
      resource: "",
      documentRule: null,
      updatedAt: null,
      updatedBy: "",
    },
    versions: [
      {
        version: 1,
        createdBy: "grn:root/iam/user/u1",
        body: { kind: "permit", text: "permit;", roleLink: null },
        createdAt: null,
      },
    ],
  }),
  ruleNames: async (org) => ({
    org: { grn: `grn:${org}/iam/org/${org}`, name: org },
    members: [],
    teams: [],
    bots: [],
    projects: [],
    installations: [],
    operators: [],
    clusters: [],
    catalogue: [],
    unread: [],
  }),
  checkRule: async () => ({
    status: "ok",
    problems: [],
    choices: null,
    text: null,
  }),
  tryRule: async () => ({ status: "ok", problems: [], results: [] }),
  ruleHistory: async () => ({ records: [], next: "" }),
  createRule: async () => "new",
  saveRuleVersion: async () => {},
  activateRule: async () => {},
  useRuleVersion: async () => {},
  deleteRule: async () => {},
  computers: async () => ({ clusters: [], bots: [] }),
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

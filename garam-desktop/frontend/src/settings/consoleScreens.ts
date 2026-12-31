import type { OrganizationKey } from "@garam/design/settings/sections";

// The console's section for each of an organization's screens that the
// app leaves to it (ADR-0476).
const SECTIONS = {
  general: "settings",
  members: "members",
  permissions: "permissions",
  access: "audit",
  skills: "skills",
  "org-connectors": "connectors",
} as const satisfies Partial<Record<OrganizationKey, string>>;

export type ConsoleScreen = keyof typeof SECTIONS;

export const isConsoleScreen = (key: string): key is ConsoleScreen =>
  key in SECTIONS;

// The console's screens a person has something to do on: an
// administrator the organization's, and Skills whoever the organization
// says may apply them (ADR-0429), whatever their role.
export function consoleScreens(
  admin: boolean,
  mayApplySkills = false,
): ConsoleScreen[] {
  return (Object.keys(SECTIONS) as ConsoleScreen[]).filter((key) =>
    key === "skills" ? mayApplySkills : admin,
  );
}

// Where the console draws the screen, or the organization's first
// without one, below the web's address.
export const consolePath = (org: string, screen?: ConsoleScreen) =>
  `/console/orgs/${encodeURIComponent(org)}${
    screen ? `/${SECTIONS[screen]}` : ""
  }`;

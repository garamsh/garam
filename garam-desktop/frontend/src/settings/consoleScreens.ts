import type { OrganizationKey } from "@garam/design/settings/sections";
import { useEffect, useState } from "react";

import type { Core } from "../core/place";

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

// Making and working on the organization's products (ADR-0476).
const MAKING = ["iam:product.manage", "iam:product.work"].map((action) => ({
  action,
  resourceType: "",
  resource: "",
}));

// Whether org's server does not deny the person making its products,
// which gives them something to do in the console whatever their role.
// Read again on coming back to the window; a read that failed says no.
export function useMakesProducts(
  core: Pick<Core, "checkPermissions">,
  org: string | undefined,
): boolean {
  const [read, setRead] = useState<{ org: string; makes: boolean }>();
  const [asked, setAsked] = useState(0);
  useEffect(() => {
    const again = () => setAsked((n) => n + 1);
    window.addEventListener("focus", again);
    return () => window.removeEventListener("focus", again);
  }, []);
  useEffect(() => {
    if (!org) return;
    let current = true;
    core.checkPermissions(org, MAKING).then(
      (answers) =>
        current &&
        setRead({ org, makes: answers.some((one) => one.decision !== "deny") }),
      () => current && setRead({ org, makes: false }),
    );
    return () => {
      current = false;
    };
  }, [core, org, asked]);
  return read !== undefined && read.org === org && read.makes;
}

// The console's sections the app leads to, those from elsewhere than its
// settings too.
const PLACES = {
  ...SECTIONS,
  products: "products",
  companyData: "settings/data",
} as const;

export type ConsolePlace = keyof typeof PLACES;

// Where the console draws the screen, or the organization's first
// without one, below the web's address.
export const consolePath = (org: string, screen?: ConsolePlace) =>
  `/console/orgs/${encodeURIComponent(org)}${
    screen ? `/${PLACES[screen]}` : ""
  }`;

// The console's page a member links their own Slack account on, below the
// web's address. It names who the app is signed in as, so that a browser
// signed in as another says so, and nothing that links whoever opens it.
export const slackLinkPage = (org: string, account: string) =>
  `/console/slack-link?${new URLSearchParams({ org, account })}`;

// The row looking through the settings, and a garam:// address, lead to.
export const slackRow = (org: string) => `slack-${org}`;

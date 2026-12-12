import { cn } from "@garam/design/lib/utils";
import { Separator } from "@garam/design/ui/separator";
import { MonitorIcon, UserIcon } from "lucide-react";
import { Fragment, useEffect, useState } from "react";

import { Advanced } from "./Advanced";
import type { Person } from "./account";
import { Automations } from "./Automations";
import { AiAccounts } from "./AiAccounts";
import { ClaudeLogin } from "./ClaudeLogin";
import { Connectors } from "./Connectors";
import { Computers } from "./Computers";
import { Groups } from "./Groups";
import { JoinOrg } from "./JoinOrg";
import { useT } from "./i18n";
import { Look } from "./Look";
import type { Word } from "./messages.en";
import { Members } from "./Members";
import { Membership } from "./Membership";
import { Notifications } from "./Notifications";
import { OrgHere } from "./OrgHere";
import { administers, type Joined, type Overview } from "./organization";
import { HubSettings } from "./HubSettings";
import { type Org, OrgBadge } from "./OrgBadge";
import type { Core } from "./place";
import { Permissions } from "./Permissions";
import { Profile } from "./Profile";
import { Secrets } from "./Secrets";
import { WorkspaceDefault } from "./WorkspaceDefault";

// Every section of Settings, in its words.
const SECTIONS = {
  profile: "settings.profile",
  ai: "settings.ai",
  notifications: "settings.notifications",
  look: "settings.look",
  here: "settings.here",
  membership: "settings.membership",
  members: "settings.members",
  join: "settings.join",
  groups: "settings.groups",
  permissions: "settings.permissions",
  computers: "settings.computers",
  connectors: "settings.connectors",
  secrets: "settings.secrets",
  automations: "settings.automations",
  workspaces: "settings.workspaces",
  limits: "settings.limits",
  advanced: "settings.advanced",
} as const satisfies Record<string, Word>;

export type SettingsSection = keyof typeof SECTIONS;

// The sections of the organization, by what the person is to it. An
// organization that does not list the person is the member's.
const OF_THE_PERSON: SettingsSection[] = [
  "profile",
  "ai",
  "notifications",
  "look",
];
const OF_AN_ADMIN: SettingsSection[] = [
  "here",
  "members",
  "groups",
  "permissions",
  "computers",
];
const OF_A_MEMBER: SettingsSection[] = ["here", "membership"];
const OF_NO_ORG: SettingsSection[] = ["join"];
const OF_THIS_PC: SettingsSection[] = [
  "connectors",
  "secrets",
  "automations",
  "workspaces",
  "limits",
  "advanced",
];

// Settings: its sections at the left, the current organization's apart
// from this PC's, and the chosen one beside them.
export function Settings({
  core,
  section: asked,
  show,
  org,
  overview,
  changed,
  account,
}: {
  core: Core;
  section: SettingsSection;
  show: (section: SettingsSection) => void;
  org?: Org;
  overview?: Overview;
  // The signed-in person, as the app holds them.
  account: {
    signedIn?: boolean;
    person?: Person;
    signIn: () => void;
    signOut: () => void;
    rename: (name: string) => Promise<void>;
  };
  // Called once the core has changed the organizations.
  changed: () => void;
}) {
  const t = useT();
  const joined = overview?.joined?.find((one) => one.id === org?.id);
  // Absent until the core answers.
  const [role, setRole] = useState<{
    org: string;
    role: string;
    failed?: boolean;
  }>();
  const orgId = org?.id;
  useEffect(() => {
    if (!orgId) return;
    let current = true;
    core.organizationRole(orgId).then(
      (answer) => current && setRole({ org: orgId, role: answer }),
      () => current && setRole({ org: orgId, role: "", failed: true }),
    );
    return () => {
      current = false;
    };
  }, [core, orgId]);
  const known = role?.org === orgId ? role?.role : undefined;
  // Until the role is known only what both have is listed. Joining
  // another organization is listed where it was asked for.
  const base = !org
    ? OF_NO_ORG
    : known === undefined
      ? ["here" as const]
      : administers(known)
        ? OF_AN_ADMIN
        : OF_A_MEMBER;
  const ofTheOrg = org && asked === "join" ? [...base, "join" as const] : base;
  const ofAnOrg = [...OF_AN_ADMIN, ...OF_A_MEMBER, ...OF_NO_ORG];
  // A section of an organization is not there for one that has none,
  // or for a role that lacks it. Until the role is known, only what
  // both roles have is shown.
  // The People of the shell asks for the members, which a member is
  // shown as their membership.
  const section = !ofAnOrg.includes(asked)
    ? asked
    : ofTheOrg.includes(asked)
      ? asked
      : asked === "members" && ofTheOrg.includes("membership")
        ? "membership"
        : ofTheOrg[0];
  const thisPc = {
    label: t("settings.thisPc"),
    mark: <PcMark />,
    sections: OF_THIS_PC,
  };
  const me = {
    label: t("settings.me"),
    mark: <PersonMark name={account.person?.name} />,
    sections: OF_THE_PERSON,
  };
  const groups = [
    me,
    org
      ? {
          label: t("settings.organizationNamed", { name: org.name }),
          mark: <OrgBadge org={org} />,
          sections: ofTheOrg,
        }
      : {
          label: t("settings.organization"),
          mark: <OrgBadge />,
          sections: ofTheOrg,
        },
    thisPc,
  ];
  const location = groups.find((one) => one.sections.includes(section))?.label;

  return (
    <>
      <p className="self-end text-xs text-muted-foreground">{location}</p>
      <div className="flex items-start gap-6">
        <nav
          aria-label={t("settings.nav")}
          className="flex w-48 shrink-0 flex-col"
        >
          {groups.map((group, at) => (
            <Fragment key={group.label}>
              {at > 0 && <Separator className="my-2" />}
              <div
                role="group"
                aria-label={group.label}
                className="flex flex-col gap-0.5"
              >
                <div className="px-2 py-1">{group.mark}</div>
                {group.sections.map((one) => (
                  <button
                    key={one}
                    type="button"
                    aria-current={one === section ? "page" : undefined}
                    onClick={() => show(one)}
                    className={cn(
                      "flex h-row-compact items-center rounded-md px-2 text-left text-sm hover:bg-accent",
                      one === section && "bg-accent font-semibold",
                    )}
                  >
                    {t(SECTIONS[one])}
                  </button>
                ))}
              </div>
            </Fragment>
          ))}
        </nav>
        <div className="flex min-w-0 flex-1 flex-col gap-4">
          {role?.org === orgId && role?.failed && (
            <p role="status" className="text-xs text-muted-foreground">
              {t("settings.roleFailed")}
            </p>
          )}
          <Page
            core={core}
            section={section}
            org={org}
            joined={joined}
            role={known ?? ""}
            overview={overview}
            changed={changed}
            account={account}
          />
        </div>
      </div>
    </>
  );
}

function Page({
  core,
  section,
  org,
  joined,
  role,
  overview,
  changed,
  account,
}: {
  core: Core;
  section: SettingsSection;
  org?: Org;
  joined?: Joined;
  role: string;
  overview?: Overview;
  changed: () => void;
  account: Parameters<typeof Settings>[0]["account"];
}) {
  const t = useT();
  switch (section) {
    case "profile":
      return <Profile {...account} />;
    case "ai":
      return (
        <section
          aria-label={t("settings.ai")}
          className="flex flex-col gap-4 pt-2"
        >
          <h1 className="text-2xl font-bold tracking-tight">
            {t("settings.ai")}
          </h1>
          <ClaudeLogin core={core} waiting={false} always />
          <AiAccounts core={core} />
        </section>
      );
    case "notifications":
      return <Notifications core={core} />;
    case "look":
      return <Look />;
    case "here":
      return (
        joined && (
          <OrgHere
            core={core}
            org={joined}
            owner={overview?.owner ?? ""}
            changed={changed}
          />
        )
      );
    case "membership":
      return joined && org && <Membership org={joined} role={role} />;
    case "members":
      return org && <Members core={core} org={org.id} role={role} />;
    case "join":
      return <JoinOrg core={core} overview={overview} changed={changed} />;
    case "groups":
      return <Groups core={core} />;
    case "permissions":
      return joined && <Permissions core={core} org={joined.id} />;
    case "computers":
      return joined && <Computers core={core} org={joined.id} />;
    case "connectors":
      return <Connectors core={core} />;
    case "secrets":
      return <Secrets core={core} />;
    case "automations":
      return <Automations core={core} />;
    case "workspaces":
      return <WorkspaceDefault core={core} />;
    case "limits":
      return <HubSettings core={core} />;
    case "advanced":
      return <Advanced core={core} />;
  }
}

// The first character the person sees in name, upper-cased.
export function initialOf(name?: string): string | undefined {
  return name
    ? [...new Intl.Segmenter().segment(name.trim())][0]?.segment.toUpperCase()
    : undefined;
}

// The mark of "Me": the first letter of the person's name, or a person's
// outline until the core has told it.
function PersonMark({ name }: { name?: string }) {
  const initial = initialOf(name);
  return (
    <span
      aria-hidden
      className="flex size-6 items-center justify-center rounded-full border bg-muted text-xs font-semibold"
    >
      {initial || <UserIcon className="size-3.5 text-muted-foreground" />}
    </span>
  );
}

function PcMark() {
  return (
    <span aria-hidden className="flex size-6 items-center justify-center">
      <MonitorIcon className="size-4 text-muted-foreground" />
    </span>
  );
}

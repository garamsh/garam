import { cn } from "@garam/design/lib/utils";
import { Separator } from "@garam/design/ui/separator";
import { MonitorIcon, UserIcon } from "lucide-react";
import { Fragment } from "react";

import { Automations } from "./Automations";
import { Connectors } from "./Connectors";
import { Groups } from "./Groups";
import { HubSettings } from "./HubSettings";
import { type Org, OrgBadge, THIS_PC_ONLY } from "./OrgSwitcher";
import type { Core } from "./place";
import { Products, WaitingCount } from "./Products";

// Every section of Settings, in its words.
const SECTIONS = {
  profile: "Profile",
  aiAccounts: "AI accounts",
  notifications: "Notifications",
  look: "Look and language",
  thisPcHere: "This PC here",
  members: "Members",
  groups: "Groups and leads",
  products: "Products",
  permissions: "Permissions",
  computers: "Computers",
  join: "Join or create",
  workspaces: "Workspaces",
  connectors: "Connectors",
  automations: "Automations",
  limits: "Bot-to-bot limits",
  advanced: "Advanced",
} as const;

export type SettingsSection = keyof typeof SECTIONS;

const MINE: SettingsSection[] = [
  "profile",
  "aiAccounts",
  "notifications",
  "look",
];
const OF_AN_ORG: SettingsSection[] = [
  "thisPcHere",
  "members",
  "groups",
  "products",
  "permissions",
  "computers",
];
// The products and their groups are the hub's, so they stay reachable
// with no organization chosen.
const OF_NO_ORG: SettingsSection[] = ["join", "groups", "products"];
const OF_THIS_PC: SettingsSection[] = [
  "workspaces",
  "connectors",
  "automations",
  "limits",
  "advanced",
];

// The first section of the current organization's group.
export const orgSection = (org?: Org): SettingsSection =>
  org ? "thisPcHere" : "join";

// Settings: its sections at the left in three groups (the user's, the
// current organization's, this PC's), and the chosen one beside them.
export function Settings({
  core,
  section,
  show,
  org,
  name,
  openedItem,
}: {
  core: Core;
  section: SettingsSection;
  show: (section: SettingsSection) => void;
  org?: Org;
  // Who is signed in, absent where nobody is known.
  name?: string;
  // The item a clicked notification opened.
  openedItem?: { item: string };
}) {
  const orgSections = org ? OF_AN_ORG : OF_NO_ORG;
  const groups = [
    {
      label: name ?? "Me",
      mark: <PersonMark name={name} />,
      sections: MINE,
    },
    {
      label: org ? `Organization · ${org.name}` : THIS_PC_ONLY,
      mark: <OrgBadge org={org} />,
      sections: orgSections,
    },
    {
      label: "This PC",
      mark: <PcMark />,
      sections: OF_THIS_PC,
    },
  ];
  // Joining is asked for from the sidebar with an organization chosen
  // too, and belongs to none.
  const location =
    section === "join"
      ? SECTIONS.join
      : (groups.find((group) => group.sections.includes(section))?.label ??
        // The chosen organization changed under the section shown.
        groups[1].label);

  return (
    <>
      <p className="self-end text-xs text-muted-foreground">{location}</p>
      <div className="flex items-start gap-6">
        <nav aria-label="Settings" className="flex w-48 shrink-0 flex-col">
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
                      "flex h-row-compact items-center justify-between gap-2 rounded-md px-2 text-left text-sm hover:bg-accent",
                      one === section && "bg-accent font-semibold",
                    )}
                  >
                    {SECTIONS[one]}
                    {one === "products" && <WaitingCount core={core} />}
                  </button>
                ))}
              </div>
            </Fragment>
          ))}
        </nav>
        <div className="flex min-w-0 flex-1 flex-col gap-4">
          <Page core={core} section={section} openedItem={openedItem} />
        </div>
      </div>
    </>
  );
}

// A section with no screen yet is its name alone.
function Page({
  core,
  section,
  openedItem,
}: {
  core: Core;
  section: SettingsSection;
  openedItem?: { item: string };
}) {
  switch (section) {
    case "groups":
      return <Groups core={core} />;
    case "products":
      return <Products core={core} opened={openedItem} />;
    case "connectors":
      return <Connectors core={core} />;
    case "automations":
      return <Automations core={core} />;
    case "limits":
      return <HubSettings core={core} />;
    default:
      return (
        <h1 className="text-2xl font-bold tracking-tight">
          {SECTIONS[section]}
        </h1>
      );
  }
}

function PersonMark({ name }: { name?: string }) {
  return (
    <span
      aria-hidden
      className="flex size-6 items-center justify-center rounded-full border bg-muted text-xs font-semibold text-muted-foreground uppercase"
    >
      {name ? [...name][0] : <UserIcon className="size-3.5" />}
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

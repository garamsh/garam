import { cn } from "@garam/design/lib/utils";
import { Separator } from "@garam/design/ui/separator";
import { MonitorIcon } from "lucide-react";
import { Fragment } from "react";

import { Automations } from "./Automations";
import { Connectors } from "./Connectors";
import { Groups } from "./Groups";
import { HubSettings } from "./HubSettings";
import { type Org, OrgBadge } from "./OrgSwitcher";
import type { Core } from "./place";
import { Products, WaitingCount } from "./Products";

// Every section of Settings, in its words.
const SECTIONS = {
  groups: "Groups and leads",
  products: "Products",
  connectors: "Connectors",
  automations: "Automations",
  limits: "Bot-to-bot limits",
} as const;

export type SettingsSection = keyof typeof SECTIONS;

const OF_THE_ORG: SettingsSection[] = ["groups", "products"];
const OF_THIS_PC: SettingsSection[] = ["connectors", "automations", "limits"];

// Settings: its sections at the left, the current organization's apart
// from this PC's, and the chosen one beside them.
export function Settings({
  core,
  section,
  show,
  org,
  openedItem,
}: {
  core: Core;
  section: SettingsSection;
  show: (section: SettingsSection) => void;
  org?: Org;
  // The item a clicked notification opened.
  openedItem?: { item: string };
}) {
  // The groups and the products are the hub's, so with no organization
  // they are this PC's.
  const thisPc = {
    label: "This PC",
    mark: <PcMark />,
    sections: org ? OF_THIS_PC : [...OF_THE_ORG, ...OF_THIS_PC],
  };
  const groups = org
    ? [
        {
          label: `Organization · ${org.name}`,
          mark: <OrgBadge org={org} />,
          sections: OF_THE_ORG,
        },
        thisPc,
      ]
    : [thisPc];
  const location = groups.find((one) => one.sections.includes(section))?.label;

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
  }
}

function PcMark() {
  return (
    <span aria-hidden className="flex size-6 items-center justify-center">
      <MonitorIcon className="size-4 text-muted-foreground" />
    </span>
  );
}

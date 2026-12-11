import { cn } from "@garam/design/lib/utils";
import { Separator } from "@garam/design/ui/separator";
import { MonitorIcon } from "lucide-react";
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
  groups: "Groups and leads",
  products: "Products",
  connectors: "Connectors",
  automations: "Automations",
  limits: "Bot-to-bot limits",
} as const;

export type SettingsSection = keyof typeof SECTIONS;

// The products and their groups are the hub's, so they stay reachable
// with no organization chosen.
const OF_THE_ORG: SettingsSection[] = ["groups", "products"];
const OF_THIS_PC: SettingsSection[] = ["connectors", "automations", "limits"];

// Settings: its sections at the left in two groups (the current
// organization's, this PC's), and the chosen one beside them.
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
  const ofTheOrg = {
    label: org ? `Organization · ${org.name}` : THIS_PC_ONLY,
    mark: <OrgBadge org={org} />,
    sections: OF_THE_ORG,
  };
  const ofThisPc = {
    label: "This PC",
    mark: <PcMark />,
    sections: OF_THIS_PC,
  };
  const location = OF_THE_ORG.includes(section)
    ? ofTheOrg.label
    : ofThisPc.label;

  return (
    <>
      <p className="self-end text-xs text-muted-foreground">{location}</p>
      <div className="flex items-start gap-6">
        <nav aria-label="Settings" className="flex w-48 shrink-0 flex-col">
          {[ofTheOrg, ofThisPc].map((group, at) => (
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

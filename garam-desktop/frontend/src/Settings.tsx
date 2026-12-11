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
import { Secrets } from "./Secrets";

// Every section of Settings, in its words.
const SECTIONS = {
  groups: "Groups and leads",
  connectors: "Connectors",
  secrets: "Secrets",
  automations: "Automations",
  limits: "Bot-to-bot limits",
} as const;

export type SettingsSection = keyof typeof SECTIONS;

const OF_THE_ORG: SettingsSection[] = ["groups"];
const OF_THIS_PC: SettingsSection[] = [
  "connectors",
  "secrets",
  "automations",
  "limits",
];

// Settings: its sections at the left, the current organization's apart
// from this PC's, and the chosen one beside them.
export function Settings({
  core,
  section: asked,
  show,
  org,
}: {
  core: Core;
  section: SettingsSection;
  show: (section: SettingsSection) => void;
  org?: Org;
}) {
  // An organization's section is not there with none chosen.
  const section = !org && OF_THE_ORG.includes(asked) ? OF_THIS_PC[0] : asked;
  const thisPc = { label: "This PC", mark: <PcMark />, sections: OF_THIS_PC };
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
                      "flex h-row-compact items-center rounded-md px-2 text-left text-sm hover:bg-accent",
                      one === section && "bg-accent font-semibold",
                    )}
                  >
                    {SECTIONS[one]}
                  </button>
                ))}
              </div>
            </Fragment>
          ))}
        </nav>
        <div className="flex min-w-0 flex-1 flex-col gap-4">
          <Page core={core} section={section} />
        </div>
      </div>
    </>
  );
}

function Page({ core, section }: { core: Core; section: SettingsSection }) {
  switch (section) {
    case "groups":
      return <Groups core={core} />;
    case "connectors":
      return <Connectors core={core} />;
    case "secrets":
      return <Secrets core={core} />;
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

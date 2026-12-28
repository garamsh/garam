import { OrgBadge } from "../components/inbox";
import { orgColor } from "../lib/org-color";
import { useT } from "./env";
import type { Space } from "./model";

// The organization a line is of, or the reader's own space. `team` is
// said after the organization's name.
export function SpaceBadge({ space, team }: { space: Space; team?: string }) {
  const t = useT();
  return (
    <OrgBadge
      name={team ? `${space.name} ${team}` : space.name}
      initial={space.own ? t("arrivals.ownSpace") : undefined}
      tint={space.own ? undefined : orgColor(space.id)}
    />
  );
}

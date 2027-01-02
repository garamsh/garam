import { OrgBadge } from "../components/inbox";
import { orgColor } from "../lib/org-color";
import { useT } from "./env";
import type { Sender, Space } from "./model";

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

// What is said after a sender's name: whether they are from outside, and
// the organization the line is of.
export function Affiliation({
  from,
  space,
  team,
}: {
  from?: Sender;
  space?: Space;
  team?: string;
}) {
  const t = useT();
  return (
    <>
      {from?.outside && (
        <span className="shrink-0 text-warn">{t("arrivals.outside")}</span>
      )}
      {space && <SpaceBadge space={space} team={team} />}
    </>
  );
}

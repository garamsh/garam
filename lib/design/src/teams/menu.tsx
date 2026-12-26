import { type Action, ActionMenu } from "./actions";
import type { TeamChange } from "./dialog";
import { useEnv } from "./env";
import type { Team } from "./port";
import type { Teamwork } from "./use-teams";

// The ⋯ of a team.
export function TeamMenu({
  team,
  work,
  ask,
}: {
  team: Team;
  work: Teamwork;
  ask: (change: TeamChange) => void;
}) {
  const { t, access } = useEnv();
  const actions: Action[] = [
    {
      label: t("team.add.action"),
      run: () => ask({ kind: "add", team }),
      denied: !work.may("add", team),
    },
    {
      label: t("team.create.under"),
      run: () => ask({ kind: "create", parent: team.grn }),
      denied: !work.may("create"),
    },
    {
      label: t("team.rename.action"),
      run: () => ask({ kind: "rename", team }),
      denied: !work.may("rename", team),
    },
    {
      label: t("team.move.action"),
      run: () => ask({ kind: "move", team }),
      denied: !work.may("move", team),
    },
    ...(access
      ? [
          {
            label: t("team.access"),
            // Never inactive: what a team may do can be read by one who
            // may not change it.
            run: () => access(team),
          },
        ]
      : []),
    {
      label: t("team.delete.action"),
      destructive: true,
      run: () => ask({ kind: "delete", team }),
      denied: !work.may("delete", team),
    },
  ];
  return <ActionMenu name={team.name} actions={actions} />;
}

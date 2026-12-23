import { Button } from "../ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuTrigger,
} from "../ui/dropdown-menu";
import { EllipsisIcon } from "lucide-react";

import { MenuEntries } from "../cowork/page/menu-entries";
import type { MenuEntry } from "../cowork/page/more";
import { useEnv } from "./env";
import type { TeamChange } from "./dialog";
import type { Team } from "./port";

// The ⋯ of a team.
export function TeamMenu({
  team,
  ask,
}: {
  team: Team;
  ask: (change: TeamChange) => void;
}) {
  const { t, access } = useEnv();
  const entries: MenuEntry[] = [
    {
      id: "add",
      label: t("team.add.action"),
      run: () => ask({ kind: "add", team }),
    },
    {
      id: "under",
      label: t("team.create.under"),
      run: () => ask({ kind: "create", parent: team.grn }),
    },
    {
      id: "rename",
      label: t("team.rename.action"),
      run: () => ask({ kind: "rename", team }),
    },
    {
      id: "move",
      label: t("team.move.action"),
      run: () => ask({ kind: "move", team }),
    },
    ...(access
      ? [{ id: "access", label: t("team.access"), run: () => access(team) }]
      : []),
    {
      id: "delete",
      label: t("team.delete.action"),
      destructive: true,
      run: () => ask({ kind: "delete", team }),
    },
  ];
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button
          data-more
          variant="ghost"
          size="icon-sm"
          aria-label={t("team.actions", { name: team.name })}
        >
          <EllipsisIcon aria-hidden />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-auto min-w-44">
        <MenuEntries entries={entries} />
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

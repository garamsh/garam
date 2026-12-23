import { Button } from "../ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "../ui/dropdown-menu";
import { EllipsisIcon } from "lucide-react";

import { useT } from "./env";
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
  const t = useT();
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
      <DropdownMenuContent align="end">
        <DropdownMenuItem onSelect={() => ask({ kind: "add", team })}>
          {t("team.add.action")}
        </DropdownMenuItem>
        <DropdownMenuItem
          onSelect={() => ask({ kind: "create", parent: team.grn })}
        >
          {t("team.create.under")}
        </DropdownMenuItem>
        <DropdownMenuItem onSelect={() => ask({ kind: "rename", team })}>
          {t("team.rename.action")}
        </DropdownMenuItem>
        <DropdownMenuItem onSelect={() => ask({ kind: "move", team })}>
          {t("team.move.action")}
        </DropdownMenuItem>
        <DropdownMenuItem
          variant="destructive"
          onSelect={() => ask({ kind: "delete", team })}
        >
          {t("team.delete.action")}
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

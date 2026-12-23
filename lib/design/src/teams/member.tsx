import { Button } from "../ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "../ui/dropdown-menu";
import { EllipsisIcon } from "lucide-react";

import { openMore } from "./context-menu";
import { useT } from "./env";
import type { Word } from "./words";
import { Face } from "./faces";
import type { Person } from "./use-teams";

const ROLES: Record<string, Word> = {
  owner: "membership.owner",
  admin: "membership.admin",
  member: "membership.member",
};

// A member or a bot in a list of them: who, what they are on, and the
// team they are in.
export function TeamMember({
  person,
  team,
  actions,
}: {
  person: Person;
  team?: string;
  actions: { label: string; run: () => void }[];
}) {
  const t = useT();
  const role = person.role && ROLES[person.role];
  return (
    <li
      onContextMenu={openMore}
      className="flex min-h-14 items-center gap-4 border-t px-2 py-2"
    >
      <Face person={person} size={40} />
      <div className="flex min-w-0 flex-1 flex-col">
        <span className="truncate text-sm font-semibold">
          {person.name || person.id}
          {person.you && ` ${t("orgPeople.you")}`}
        </span>
        <span className="truncate text-xs text-muted-foreground">
          {person.bot ? t("orgPeople.bot") : role && t(role)}
        </span>
      </div>
      <span className="min-w-0 flex-1 truncate text-sm max-sm:empty:hidden">
        {person.doing}
      </span>
      {team !== undefined && (
        <span className="w-16 truncate text-xs text-muted-foreground sm:w-28">
          {team}
        </span>
      )}
      <DropdownMenu>
        <DropdownMenuTrigger asChild>
          <Button
            data-more
            variant="ghost"
            size="icon-sm"
            aria-label={t("team.actions", { name: person.name || person.id })}
          >
            <EllipsisIcon aria-hidden />
          </Button>
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end">
          {actions.map((one) => (
            <DropdownMenuItem key={one.label} onSelect={one.run}>
              {one.label}
            </DropdownMenuItem>
          ))}
        </DropdownMenuContent>
      </DropdownMenu>
    </li>
  );
}

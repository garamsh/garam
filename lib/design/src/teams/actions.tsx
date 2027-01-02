import { EllipsisIcon, type LucideIcon } from "lucide-react";
import { Fragment } from "react";

import { Button } from "../ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "../ui/dropdown-menu";
import { useT } from "./env";

export interface Action {
  label: string;
  run: () => void;
  // Drawn before the label.
  icon?: LucideIcon;
  destructive?: boolean;
  // The account may not do this, so it is not offered.
  denied?: boolean;
}

// The ⋯ of a team or a member.
export function ActionMenu({
  name,
  actions,
}: {
  name: string;
  actions: Action[];
}) {
  const t = useT();
  return <MoreMenu label={t("team.actions", { name })} actions={actions} />;
}

// A ⋯ by what it is called, which a right click on its row opens too.
// None where nothing is left to offer.
export function MoreMenu({
  label,
  actions,
}: {
  label: string;
  actions: Action[];
}) {
  const offered = actions.filter((one) => !one.denied);
  if (offered.length === 0) return null;
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button data-more variant="ghost" size="icon-sm" aria-label={label}>
          <EllipsisIcon aria-hidden />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-auto min-w-44">
        {offered.map((one, at) => (
          <Fragment key={one.label}>
            {one.destructive && at > 0 && <DropdownMenuSeparator />}
            <DropdownMenuItem
              variant={one.destructive ? "destructive" : "default"}
              onSelect={one.run}
            >
              {one.icon && <one.icon aria-hidden />}
              {one.label}
            </DropdownMenuItem>
          </Fragment>
        ))}
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

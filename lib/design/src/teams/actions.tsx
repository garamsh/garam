import { EllipsisIcon } from "lucide-react";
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
  destructive?: boolean;
  // The account may not do this; the line stays and says so.
  denied?: boolean;
}

// The ⋯ of a team or a member, which a right click on either opens too.
export function ActionMenu({
  name,
  actions,
}: {
  name: string;
  actions: Action[];
}) {
  const t = useT();
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button
          data-more
          variant="ghost"
          size="icon-sm"
          aria-label={t("team.actions", { name })}
        >
          <EllipsisIcon aria-hidden />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-auto min-w-44">
        {actions.map((one, at) => (
          <Fragment key={one.label}>
            {one.destructive && at > 0 && <DropdownMenuSeparator />}
            <DropdownMenuItem
              variant={one.destructive ? "destructive" : "default"}
              aria-disabled={one.denied || undefined}
              onSelect={(event) =>
                one.denied ? event.preventDefault() : one.run()
              }
              className={one.denied ? "opacity-50" : undefined}
            >
              {one.label}
              {one.denied && (
                <span className="ml-auto pl-4 text-xs text-muted-foreground">
                  {t("team.denied")}
                </span>
              )}
            </DropdownMenuItem>
          </Fragment>
        ))}
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

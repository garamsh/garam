import { Fragment } from "react";

import { cn } from "../../lib/class-names";
import {
  DropdownMenuCheckboxItem,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuShortcut,
} from "../../ui/dropdown-menu";
import type { MenuEntry } from "./more";
import { ariaKeys } from "../../lib/keys";

// The lines of a page's menu, wherever it opens: the ⋯ of the open page,
// of a row of the tree and of a row of a list. What destroys stands
// apart at the foot.
export function MenuEntries({
  entries,
  roomy,
}: {
  entries: MenuEntry[];
  // The page's own menu: taller lines, and the trash set apart by its
  // line and its place alone.
  roomy?: boolean;
}) {
  const className = roomy ? "h-8 gap-2 px-2 py-0 touch:h-11" : undefined;
  return entries.map((e, at) => {
    const Icon = e.icon;
    const keys = e.key && {
      "aria-keyshortcuts": ariaKeys(
        `Control+Alt+${e.key.toUpperCase()}`,
      ),
    };
    const words = (
      <>
        {Icon && <Icon className="text-muted-foreground" />}
        {e.label}
        {e.shortcut && (
          <DropdownMenuShortcut className="pl-6">
            {e.shortcut}
          </DropdownMenuShortcut>
        )}
      </>
    );
    return (
      <Fragment key={e.id}>
        {e.destructive && at > 0 && (
          <DropdownMenuSeparator className={cn(roomy && "mx-0 my-1.5")} />
        )}
        {e.checked === undefined ? (
          <DropdownMenuItem
            className={className}
            variant={e.destructive && !roomy ? "destructive" : "default"}
            onSelect={e.run}
            {...keys}
          >
            {words}
          </DropdownMenuItem>
        ) : (
          <DropdownMenuCheckboxItem
            // The switch says it, so the check mark is not drawn.
            className={cn(
              className,
              "*:data-[slot=dropdown-menu-checkbox-item-indicator]:hidden",
            )}
            checked={e.checked}
            onSelect={e.run}
            {...keys}
          >
            {words}
            <span
              aria-hidden
              className={cn(
                "ml-auto flex h-4 w-7 shrink-0 items-center rounded-full p-0.5",
                e.checked ? "justify-end bg-primary" : "bg-input",
              )}
            >
              <span className="size-3 rounded-full bg-background" />
            </span>
          </DropdownMenuCheckboxItem>
        )}
      </Fragment>
    );
  });
}

import { Fragment } from "react";

import {
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuShortcut,
} from "../../ui/dropdown-menu";
import type { MenuEntry } from "./more";

// The lines of a page's menu, wherever it opens: the ⋯ of the open page,
// of a row of the tree and of a row of a list. What destroys stands
// apart at the foot.
export function MenuEntries({ entries }: { entries: MenuEntry[] }) {
  return entries.map((e, at) => (
    <Fragment key={e.id}>
      {e.destructive && at > 0 && <DropdownMenuSeparator />}
      <DropdownMenuItem
        variant={e.destructive ? "destructive" : "default"}
        onSelect={e.run}
        {...(e.key && {
          "aria-keyshortcuts": `Control+Alt+${e.key.toUpperCase()}`,
        })}
      >
        {e.label}
        {e.shortcut && (
          <DropdownMenuShortcut className="pl-6">
            {e.shortcut}
          </DropdownMenuShortcut>
        )}
      </DropdownMenuItem>
    </Fragment>
  ));
}

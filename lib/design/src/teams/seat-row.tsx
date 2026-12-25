import { BotIcon } from "lucide-react";

import { ActionMenu } from "./actions";
import { openMore } from "./context-menu";
import type { TeamSeat } from "./env";

// A seat no bot is in, in the list of a team's members and as tall.
export function TeamSeatRow({ seat }: { seat: TeamSeat }) {
  return (
    <li
      onContextMenu={openMore}
      className="flex min-h-14.5 items-center gap-3.5 border-t px-1.5 py-2 max-md:min-h-17 max-md:px-0 max-md:py-2.5"
    >
      <span
        aria-hidden
        className="flex size-8.5 shrink-0 items-center justify-center rounded-full border border-dashed text-muted-foreground"
      >
        <BotIcon className="size-4" />
      </span>
      <div className="flex min-w-0 flex-1 flex-col">
        <span className="truncate text-sm font-semibold">{seat.name}</span>
        <span className="truncate text-xs text-muted-foreground">
          {seat.says}
        </span>
      </div>
      <ActionMenu name={seat.name} actions={seat.actions} />
    </li>
  );
}

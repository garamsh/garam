import { BotIcon } from "lucide-react";

import { Button } from "../ui/button";
import { MoreMenu } from "./actions";
import { openMore } from "./context-menu";
import type { TeamSeat } from "./env";

// A seat in a list as tall as a member's row: what it is for under its
// name, and where it stands beside it.
export function TeamSeatRow({ seat }: { seat: TeamSeat }) {
  return (
    <li
      onContextMenu={openMore}
      className="flex min-h-14.5 items-center gap-3.5 border-t px-1.5 py-2 max-md:min-h-17 max-md:gap-2.5 max-md:px-0 max-md:py-2.5"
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
          {seat.job}
        </span>
      </div>
      <div className="flex max-w-2/5 min-w-0 flex-col items-end text-right text-xs wrap-anywhere text-muted-foreground">
        <span>{seat.state}</span>
        {seat.notes.map((note) => (
          <span key={note}>{note}</span>
        ))}
      </div>
      {seat.primary && (
        <Button variant="outline" size="sm" onClick={seat.primary.run}>
          {seat.primary.label}
        </Button>
      )}
      <MoreMenu label={seat.more} actions={seat.actions} />
    </li>
  );
}

// The seats no bot is in, apart from who is there.
export function VacantSeats({
  title,
  seats,
}: {
  title: string;
  seats: TeamSeat[];
}) {
  if (seats.length === 0) return null;
  return (
    <section aria-label={title} className="flex flex-col gap-2 pt-3">
      <h3 className="text-sm font-semibold">{title}</h3>
      <ul>
        {seats.map((seat) => (
          <TeamSeatRow key={seat.id} seat={seat} />
        ))}
      </ul>
    </section>
  );
}

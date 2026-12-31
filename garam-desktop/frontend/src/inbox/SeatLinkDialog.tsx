import { Dialog, DialogContent, DialogTitle } from "@garam/design/ui/dialog";
import { useCallback, useEffect, useRef, useState } from "react";

import type { SeatLink } from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/app";
import { Kind } from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/participant";
import type { HubCore } from "../core/hub";
import { useT } from "../i18n";
import { InboxSeat, type SeatCore, seatWaits } from "./InboxSeat";

type SeatView = Awaited<ReturnType<SeatCore["seats"]>>[number];

// The request a garam:// address names, over whatever screen is shown.
// The address is only matched against the person's own requests, so one
// that names no such request shows nothing (ADR-0426).
export function SeatLinkDialog({
  core,
  participants,
  link,
  organizations,
  addAccount,
  close,
}: {
  core: SeatCore;
  participants: HubCore["participants"];
  link: SeatLink;
  organizations: ReadonlyMap<string, string>;
  addAccount: () => void;
  close: () => void;
}) {
  const t = useT();
  const [shown, setShown] = useState<{
    seat: SeatView;
    bots: { id: string; name: string }[];
  }>();
  const now = useRef(close);
  useEffect(() => {
    now.current = close;
  });
  // Reads the request again, and closes once it no longer waits.
  const read = useCallback(async () => {
    try {
      const [seats, all] = await Promise.all([
        core.seats(),
        participants().catch(() => []),
      ]);
      const seat = seats.find(
        (one) =>
          seatWaits(one) &&
          one.organization === link.organization &&
          one.request?.id === link.request,
      );
      if (!seat || !organizations.has(seat.organization)) now.current();
      else
        setShown({
          seat,
          bots: all.filter((one) => one.kind === Kind.KindBot),
        });
    } catch {
      now.current();
    }
  }, [core, participants, link, organizations]);
  useEffect(() => {
    void read();
  }, [read]);
  if (!shown) return null;
  const { seat, bots } = shown;
  return (
    <Dialog open onOpenChange={(open) => !open && close()}>
      <DialogContent className="max-h-[85vh] gap-3 overflow-y-auto p-6">
        <DialogTitle className="sr-only">{t("arrivals.why.seat")}</DialogTitle>
        <InboxSeat
          core={core}
          seat={seat}
          organization={organizations.get(seat.organization)!}
          bots={bots}
          addAccount={() => {
            close();
            addAccount();
          }}
          done={() => void read()}
        />
      </DialogContent>
    </Dialog>
  );
}

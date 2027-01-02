import { Button } from "@garam/design/ui/button";
import { useCallback, useState } from "react";

import type { Core } from "../core/place";
import { useT } from "../i18n";
import { useRead } from "../lib/useRead";
import { SeatApply } from "./SeatApply";

// The application for a seat with a bot of this PC from its own page
// (ADR-0508): an organization's Bots lists only the bots with a seat
// there. Nothing is offered for a bot a registration made or already
// holds.
export function BotSeatAsk({
  core,
  org,
  bot,
}: {
  core: Core;
  org: { id: string; name: string };
  bot: string;
}) {
  const t = useT();
  const read = useCallback(() => core.registrations(), [core]);
  const registered = useRead(read).data;
  const [applying, setApplying] = useState(false);
  const [sent, setSent] = useState(false);
  if (!registered || registered.some((r) => r.bot === bot)) return null;
  return (
    <>
      {sent ? (
        <p role="status" className="text-sm">
          {t("apply.sent", { organization: org.name })}
        </p>
      ) : (
        <Button
          size="sm"
          variant="outline"
          className="self-start"
          onClick={() => setApplying(true)}
        >
          {t("botProfile.apply", { organization: org.name })}
        </Button>
      )}
      {applying && (
        <SeatApply
          core={core}
          org={org}
          taken={[]}
          bot={bot}
          close={(done) => {
            setApplying(false);
            if (done) setSent(true);
          }}
        />
      )}
    </>
  );
}

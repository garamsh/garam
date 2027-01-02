import { SeatDraftDialog } from "@garam/design/seats/draft-dialog";
import { SeatsProvider } from "@garam/design/seats/env";
import { useCallback, useMemo, useState } from "react";

import type { Core } from "../core/place";
import { useT } from "../i18n";
import { useRead } from "../lib/useRead";
import { useNames } from "../lib/names";
import { seatsPort, useSeatsEnv } from "../teams/seatsPort";

// The application for a new seat written from one of the owner's bots
// (ADR-0394): its name and instructions fill the form, and both may be
// rewritten, since the organization's bot is another bot. bot fixes
// which one, as a bot's profile asks; without it the owner picks.
export function SeatApply({
  core,
  org,
  taken,
  bot,
  close,
}: {
  core: Core;
  org: { id: string; name: string };
  // Bots that registrations made: not the owner's to apply with.
  taken: string[];
  bot?: string;
  // The application was sent, or given up.
  close: (sent: boolean) => void;
}) {
  const t = useT();
  const env = useSeatsEnv();
  const port = useMemo(() => seatsPort(core), [core]);
  const listing = useRead(core.listBots);
  const names = useNames(core);
  const mine = bot
    ? [bot]
    : (listing.data?.bots ?? [])
        .map((one) => one.name)
        .filter((name) => !taken.includes(name));
  const [picked, setPicked] = useState("");
  const chosen = picked || mine[0] || "";
  const read = useCallback(
    async () =>
      chosen
        ? {
            name: chosen,
            job: "",
            instructions: (await core.readBot(chosen)).settings.definition.soul,
          }
        : undefined,
    [core, chosen],
  );
  const terms = useRead(read);
  // What was read of the bot chosen before is not this one's.
  const filled = terms.data?.name === chosen ? terms.data : undefined;
  return (
    <SeatsProvider env={env}>
      <SeatDraftDialog
        title={t("apply.title", { organization: org.name })}
        action={t("seat.apply")}
        initial={filled}
        above={
          <>
            <p className="text-sm text-muted-foreground">{t("apply.note")}</p>
            {!bot && mine.length > 0 && (
              <label className="flex flex-col gap-1.5 text-sm font-medium">
                {t("apply.bot")}
                <select
                  value={chosen}
                  onChange={(event) => setPicked(event.target.value)}
                  className="h-9 rounded-md border bg-background px-2 text-sm font-normal"
                >
                  {mine.map((name) => (
                    <option key={name} value={name}>
                      {names(name)}
                    </option>
                  ))}
                </select>
              </label>
            )}
            {terms.failure && (
              <p role="alert" className="text-xs text-danger">
                {t("apply.unread", { reason: terms.failure })}
              </p>
            )}
          </>
        }
        save={(draft) =>
          port.apply(org.id, { terms: draft.terms }).then(() => undefined)
        }
        close={close}
      />
    </SeatsProvider>
  );
}

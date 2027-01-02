import { useCallback } from "react";

import type { Bot, Core } from "../core/place";
import { useFormat, useT } from "../i18n";
import { useRead } from "../lib/useRead";
import { BotBlocked } from "./BotBlocked";
import { clock, stateOf } from "./state";

export type SeatBotCore = Pick<Core, "registrations" | "seats">;

// Why an organization's bot is not ready, with the sign-in it waits for,
// where it runs on this PC: to its owner alone, whose core holds its seat
// or registration. Anyone else is shown nothing.
export function SeatBotBlocked({
  core,
  org,
  grn,
  bots,
  className,
}: {
  core: SeatBotCore;
  org: string;
  // What the organization names the bot by.
  grn: string;
  // The bots of this PC.
  bots: readonly Bot[];
  className?: string;
}) {
  const t = useT();
  const format = useFormat();
  const { data: name } = useRead(
    useCallback(async () => {
      const slug = grn.split("/").pop();
      const [registrations, seats] = await Promise.all([
        core.registrations(),
        core.seats(),
      ]);
      return (
        registrations.find((r) => r.organization === org && r.slug === slug)
          ?.bot ||
        seats.find(
          (s) => s.organization === org && (s.slug || `reg-${s.id}`) === slug,
        )?.bot
      );
    }, [core, org, grn]),
  );
  const bot = name && bots.find((one) => one.name === name);
  if (!bot) return null;
  return (
    <BotBlocked
      state={stateOf(bot, t, (at) => clock(at, format.time))}
      harness={bot.harness}
      className={className}
    />
  );
}

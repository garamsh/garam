import { BotAvatar } from "@garam/design/components/bot-avatar";
import { StatusFace } from "@garam/design/components/status-mark";
import { parseBotLook } from "@garam/design/lib/bot-look";
import { MonitorIcon } from "lucide-react";

import { useT } from "../../i18n";
import { Named } from "./Named";
import type { FarBot } from "./useFars";

export function FarAvatar({ of, size }: { of: FarBot; size: number }) {
  return (
    <BotAvatar
      botId={of.bot.ID}
      look={parseBotLook(of.bot.Look, of.bot.ID)}
      size={size}
    />
  );
}

export const farStatus = ({ pc, bot }: FarBot) =>
  !pc.On ? "offline" : bot.Working ? "working" : "online";

export function FarStatusFace({ of, size }: { of: FarBot; size: number }) {
  const t = useT();
  const status = farStatus(of);
  return (
    <StatusFace
      kind="bot"
      status={status}
      size={size}
      label={t(`team.status.${status}`)}
    >
      <FarAvatar of={of} size={size} />
    </StatusFace>
  );
}

// Which PC a bot is of: its name, and that it is off where it is; doing
// is said in its place while the bot works.
export function FarPlace({ of, doing }: { of: FarBot; doing?: string }) {
  return (
    <>
      <MonitorIcon aria-hidden className="size-3.5 shrink-0" />
      <span className="truncate">
        {doing ? (
          <bdi>{doing}</bdi>
        ) : of.pc.On ? (
          <bdi>{of.pc.Name}</bdi>
        ) : (
          <Named word="far.pcOff" name={of.pc.Name} />
        )}
      </span>
    </>
  );
}

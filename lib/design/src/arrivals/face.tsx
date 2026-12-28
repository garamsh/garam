import { BotAvatar } from "../components/bot-avatar";
import { InboxInitial } from "../components/inbox";
import { StatusFace, type BotStatus } from "../components/status-mark";
import { lookOfAnswer } from "../lib/bot-look";
import type { Sender } from "./model";

// Who something is from, with how they stand where that is known.
export function Face({
  sender,
  size = 36,
}: {
  sender: Sender;
  size?: 24 | 36;
}) {
  const face = sender.bot ? (
    <BotAvatar
      botId={sender.id}
      look={sender.look ? lookOfAnswer(sender.look, sender.id) : undefined}
      size={size}
    />
  ) : size === 36 ? (
    <InboxInitial name={sender.name} />
  ) : (
    <span
      aria-hidden
      className="flex size-6 shrink-0 items-center justify-center rounded-full bg-foreground/8 text-caption text-muted-foreground uppercase"
    >
      {[...sender.name][0]}
    </span>
  );
  const status: BotStatus | null | undefined = sender.status;
  if (!status || size !== 36) return face;
  const label = sender.name;
  return sender.bot ? (
    <StatusFace kind="bot" status={status} size={size} label={label}>
      {face}
    </StatusFace>
  ) : (
    <StatusFace
      kind="person"
      status={status === "working" ? "online" : status}
      size={size}
      label={label}
    >
      {face}
    </StatusFace>
  );
}

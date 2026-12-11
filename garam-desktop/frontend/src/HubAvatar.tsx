import { BotAvatar } from "@garam/design/components/bot-avatar";
import { parseBotLook } from "@garam/design/lib/bot-look";
import { createContext, useContext } from "react";

// The saved look of each bot of the hub, by identifier: empty text for
// one nobody decorated.
export const LooksContext = createContext<ReadonlyMap<string, string>>(
  new Map(),
);

// A bot as it is drawn wherever it is named: with its saved look, or
// the one its identifier picks.
export function HubAvatar({ id, size }: { id: string; size: number }) {
  const saved = useContext(LooksContext).get(id) ?? "";
  return <BotAvatar botId={id} look={parseBotLook(saved, id)} size={size} />;
}

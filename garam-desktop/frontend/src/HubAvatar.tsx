import { BotAvatar } from "@garam/design/components/bot-avatar";
import {
  type AnsweredLook,
  lookOfAnswer,
  parseBotLook,
} from "@garam/design/lib/bot-look";
import { createContext, useContext } from "react";

// The saved look of each bot of the hub, by identifier: empty text for
// one nobody decorated.
export const LooksContext = createContext<ReadonlyMap<string, string>>(
  new Map(),
);

// A bot as it is drawn wherever it is named: with its saved look, or
// the one its identifier picks. A bot that is not the hub's is drawn
// with `look`, the one garam answered.
export function HubAvatar({
  id,
  size,
  look,
}: {
  id: string;
  size: number;
  look?: AnsweredLook | null;
}) {
  const saved = useContext(LooksContext).get(id);
  const drawn =
    saved === undefined && look
      ? lookOfAnswer(look, id)
      : parseBotLook(saved ?? "", id);
  return <BotAvatar botId={id} look={drawn} size={size} />;
}

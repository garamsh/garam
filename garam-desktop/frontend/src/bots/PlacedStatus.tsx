import { BOT_STATUS } from "@garam/design/lib/bot-status";
import { useCallback } from "react";

import { availabilityState, type PlacedState, TONE_DOT } from "./placedState";
import type { ChatBot, HubCore } from "../core/hub";
import { useT } from "../i18n";
import { useRead } from "../lib/useRead";

// How a bot placed on a cluster stands, as a dot and its word; nothing
// until garam has answered.
export function PlacedStatus({
  core,
  bot,
}: {
  core: Pick<HubCore, "chatBotAvailability">;
  bot: ChatBot;
}) {
  const t = useT();
  const read = useCallback(
    () =>
      core.chatBotAvailability(bot).then(
        availabilityState,
        // A state garam did not answer is one not checked, as the
        // console says it.
        (): PlacedState => "notChecked",
      ),
    [core, bot],
  );
  const { data: state } = useRead(read);
  if (!state) return null;
  return (
    <span className="flex shrink-0 items-center gap-1.5">
      <span
        aria-hidden
        className={`size-2 rounded-full ${state === "notChecked" ? TONE_DOT.neutral : TONE_DOT[BOT_STATUS[state].tone]}`}
      />
      {t(`orgBots.state.${state}`)}
    </span>
  );
}

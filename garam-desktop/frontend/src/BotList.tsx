import { Button } from "@garam/design/ui/button";
import { BotIcon } from "lucide-react";
import type { ReactNode } from "react";

import { declaredAI, useAIWords } from "./botAI";
import { BotProfile } from "./BotProfile";
import { PersonalBotNotice } from "./PersonalBotNotice";
import { type BotRow, BotTable } from "./BotTable";
import { Dot } from "./Dot";
import { EmptyPane } from "./EmptyPane";
import { useFormat, useT } from "./i18n";
import { useNames } from "./names";
import type { Bot, Core } from "./place";
import { RegistrationState } from "./registeredBots";
import { clock, stateOf } from "./state";
import type { Undoable } from "./Toast";
import { usePolled } from "./usePolled";

// The bots of this PC on the person's own Bots: the list, and the
// profile of the one opened beside it. Where the PC holds none, what
// to do instead.
export function BotList({
  core,
  bots,
  selected,
  open,
  newBot,
  changed,
  paused,
  chat,
  signIn,
}: {
  core: Core;
  bots: Bot[];
  // The bot whose profile is open.
  selected?: string;
  open: (name?: string) => void;
  newBot: () => void;
  // A bot was changed: the list is read again.
  changed: () => void;
  paused: (done: Undoable) => void;
  // Opens the chat with a bot.
  chat: (name: string) => void;
  // The login the bots wait for, drawn under the screen's header.
  signIn?: ReactNode;
}) {
  const t = useT();
  const format = useFormat();
  const words = useAIWords(core);
  const names = useNames(core);
  // The bots an organization's registration ended for: they stay the
  // owner's (ADR-0394).
  const registered = usePolled(core.registrations);
  const left = new Set(
    (registered.data ?? [])
      .filter((one) => one.state === RegistrationState.StateEnded)
      .map((one) => one.bot),
  );
  const notice = <PersonalBotNotice core={core} bots={bots} />;
  if (!bots.length) {
    return (
      <>
        {notice}
        <EmptyPane
          icon={BotIcon}
          heading
          line={t("botList.none")}
          action={
            <Button variant="outline" onClick={newBot}>
              {t("chat.newBot")}
            </Button>
          }
        />
        <div className="px-6 pb-4 empty:hidden">{signIn}</div>
      </>
    );
  }
  const rows = bots.map((bot): BotRow => {
    const { kind } = stateOf(bot, t, (at) => clock(at, format.time));
    return {
      id: bot.name,
      name: names(bot.name),
      avatar: bot.name,
      word: t(`state.${kind}`),
      dot: <Dot kind={kind} />,
      ai: words(declaredAI(bot)),
      note: left.has(bot.name) ? t("botList.left") : undefined,
      bot,
    };
  });
  const opened = bots.find((bot) => bot.name === selected);
  return (
    <>
      {notice}
      <BotTable
        title={t("menu.mybots")}
        rows={rows}
        chosen={selected}
        choose={open}
        held={{ org: "", screen: "botList" }}
        core={core}
        changed={changed}
        newBot={newBot}
        above={signIn && <div className="empty:hidden">{signIn}</div>}
      >
        {selected !== undefined && (
          <BotProfile
            key={selected}
            core={core}
            name={selected}
            bot={opened}
            now={Date.now()}
            changed={changed}
            paused={paused}
            close={() => open(undefined)}
            chat={() => chat(selected)}
          >
            {left.has(selected) && (
              <p className="text-xs text-muted-foreground">
                {t("botList.leftLine")}
              </p>
            )}
          </BotProfile>
        )}
      </BotTable>
    </>
  );
}

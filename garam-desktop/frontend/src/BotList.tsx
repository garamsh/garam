import { BotsEmpty } from "@garam/design/bots/empty";
import { listedWorks, useNow } from "@garam/design/chat/work";
import { ScreenHead } from "@garam/design/components/screen-head";
import { Button } from "@garam/design/ui/button";
import { useState } from "react";

import { declaredAI, useAIWords } from "./botAI";
import { BotProfile } from "./BotProfile";
import { PersonalBotNotice } from "./PersonalBotNotice";
import { type BotRow, BotTable } from "./BotTable";
import { Dot } from "./Dot";
import { useFormat, useT } from "./i18n";
import { useNames } from "./names";
import type { Bot, Core } from "./place";
import { RegistrationState } from "./registeredBots";
import { clock, stateOf, botStateWord } from "./state";
import type { Undoable } from "./Toast";
import { usePolled } from "./usePolled";
import { drawnWork, useSay, useWorks, listable } from "./works";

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
  // Opens the chat with a bot, its panel at one of its works where one
  // is named.
  chat: (name: string, work?: string) => void;
}) {
  const t = useT();
  const format = useFormat();
  const words = useAIWords(core);
  const names = useNames(core);
  const say = useSay();
  const works = useWorks(core);
  // The bot a row asked to delete, until its profile has heard it.
  const [removing, setRemoving] = useState<string>();
  const now = useNow(false, !!works.data?.length);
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
        {/* The title and its count stay; one line and the button
            sit in the middle (ADR-0398). */}
        <div className="flex min-h-0 flex-1 flex-col gap-6 px-4 pb-7.5 md:px-10 md:pt-7.5">
          <ScreenHead title={t("menu.mybots")} count={0} />
          <BotsEmpty
            line={t("botList.none")}
            action={
              <Button variant="outline" size="lg" onClick={newBot}>
                {t("chat.newBot")}
              </Button>
            }
          />
        </div>
      </>
    );
  }
  const rows = bots.map((bot): BotRow & { busy: boolean } => {
    const { kind } = stateOf(bot, t, (at) => clock(at, format.time));
    const all = (works.data ?? [])
      .filter((work) => work.bot === bot.name && listable(work))
      .map((work) => drawnWork(work));
    // A bot that pauses after its task still works on it.
    const inHand =
      (kind === "working" || kind === "pausing") &&
      listedWorks(all, now).find((work) => work.state === "running");
    return {
      busy: !!inHand,
      id: bot.name,
      name: names(bot.name),
      avatar: bot.name,
      word: inHand ? (inHand.name ?? t("work.working")) : botStateWord(kind, t),
      works: {
        all,
        say,
        time: (at) => clock(at, format.time),
        open: (id) => chat(bot.name, id),
      },
      dot: <Dot kind={kind} />,
      ai: words(declaredAI(bot), "column"),
      note: left.has(bot.name) ? t("botList.left") : undefined,
      bot,
    };
  });
  // Those that work stand first.
  rows.sort((a, b) => Number(b.busy) - Number(a.busy));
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
        remove={(bot) => {
          setRemoving(bot.name);
          open(bot.name);
        }}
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
            removing={removing === selected}
            asked={() => setRemoving(undefined)}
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

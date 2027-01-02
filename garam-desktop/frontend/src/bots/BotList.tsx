import { FarsContext } from "../far/useFars";
import { BotsEmpty } from "@garam/design/bots/empty";
import { listedWorks, useNow } from "@garam/design/chat/work";
import { ScreenHead } from "@garam/design/components/screen-head";
import { useHeldScroll } from "@garam/design/hooks/use-held";
import { Button } from "@garam/design/ui/button";
import { type ReactNode, useContext, useState } from "react";

import { declaredAI, useAIWords } from "./botAI";
import { BotSeatAsk } from "./BotSeatAsk";
import { BotProfile } from "./BotProfile";
import { type BotSkillsSource, SkillsOfBot } from "../skills/botSkills";
import { PersonalBotNotice } from "./PersonalBotNotice";
import { type BotRow, BotTable } from "./BotTable";
import { Dot } from "./Dot";
import { useFormat, useT } from "../i18n";
import { useNames } from "../lib/names";
import { HereBanner, SetupBots, SpaceNotice } from "../linux/SetupBots";
import { useNoBotsLine, usePlatform } from "../lib/platform";
import type { Bot, Core, Listing } from "../core/place";
import { RegistrationState } from "../core/registeredBots";
import { atWorkInChats, clock, stateOf, botStateWord } from "./state";
import type { Undoable } from "../components/Toast";
import { usePolled } from "../lib/usePolled";
import { drawnWork, useSay, useWorks, listable } from "../chat/works";

const nobody = async () => [];

// The bot's own page, which scrolls as a whole and is where it was
// left.
function PageScroll({ name, children }: { name: string; children: ReactNode }) {
  const scrolled = useHeldScroll({ org: "", screen: "botPage", id: name });
  return (
    <div ref={scrolled} className="min-h-0 flex-1 overflow-y-auto">
      {children}
    </div>
  );
}

// The bots of this PC on the person's own Bots: the list, and the own
// page of the one opened (ADR-0435). Where the PC holds none, what to do
// instead.
export function BotList({
  core,
  bots,
  selected,
  open,
  newBot,
  changed,
  paused,
  chat,
  skills,
  showConnectors,
  org,
  teams,
  tasks,
  chatBots,
}: {
  // The tasks of a bot, for its page in the new frame.
  tasks?: (bot: { name: string; called: string }) => ReactNode;
  // Leads to the Teams screen of the new frame, whose bot page this
  // then is; absent in the old menus.
  teams?: () => void;
  // The Bots that hold the bots' further chats, as the place lists them.
  chatBots?: Listing["chatBots"];
  core: Core;
  // The organization a bot may ask a seat of, absent for none.
  org?: { id: string; name: string };
  bots: Bot[];
  // The bot whose profile is open.
  selected?: string;
  open: (name?: string) => void;
  // Absent while no bot of this PC can be made.
  newBot?: () => void;
  // A bot was changed: the list is read again.
  changed: () => void;
  paused: (done: Undoable) => void;
  // Opens the chat with a bot, its panel at one of its works where one
  // is named.
  chat: (name: string, work?: string) => void;
  // Absent where the app keeps no skills.
  skills?: BotSkillsSource;
  // Set where the open bot's connector settings were asked for.
  showConnectors?: () => void;
}) {
  const t = useT();
  const format = useFormat();
  const words = useAIWords(core);
  const names = useNames(core);
  const say = useSay();
  const far = useContext(FarsContext);
  const noBots = useNoBotsLine();
  const { noBots: whyNone, botsApart } = usePlatform();
  const notSetUp = whyNone === "notSetUp";
  const works = useWorks(core);
  // The bot a row asked to delete, until its profile has heard it.
  const [removing, setRemoving] = useState<string>();
  const now = useNow(false, !!works.data?.length);
  const participants = usePolled(skills?.library.participants ?? nobody);
  // The bots an organization's registration ended for: they stay the
  // owner's (ADR-0394).
  const registered = usePolled(core.registrations);
  const left = new Set(
    (registered.data ?? [])
      .filter((one) => one.state === RegistrationState.StateEnded)
      .map((one) => one.bot),
  );
  const notice = <PersonalBotNotice core={core} bots={bots} />;
  if (!bots.length && !far.bots.length) {
    if (notSetUp && core.linux) return <SetupBots port={core.linux} />;
    return (
      <>
        {notice}
        {/* The title and its count stay; one line and the button
            sit in the middle (ADR-0398). */}
        <div className="flex min-h-0 flex-1 flex-col gap-6 px-4 pb-7.5 md:px-10 md:pt-7.5">
          <ScreenHead title={t("menu.mybots")} count={noBots ? undefined : 0} />
          {botsApart && core.linux && <SpaceNotice port={core.linux} />}
          <BotsEmpty
            line={noBots ?? t("botList.none")}
            action={
              noBots ? undefined : (
                <Button variant="outline" size="lg" onClick={newBot}>
                  {t("chat.newBot")}
                </Button>
              )
            }
          />
        </div>
      </>
    );
  }
  const inChats = atWorkInChats(chatBots ?? {});
  const rows = bots.map((bot): BotRow & { busy: boolean } => {
    const said = stateOf(bot, t, (at) => clock(at, format.time)).kind;
    // It is at work where a further chat of its is.
    const kind = said === "ready" && inChats.has(bot.name) ? "working" : said;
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
  const profile = selected !== undefined && (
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
      showConnectors={showConnectors}
      removing={removing === selected}
      asked={() => setRemoving(undefined)}
      page={
        opened && {
          framed: !!teams,
          tasks: tasks?.({ name: selected, called: names(selected) }),
          back: teams
            ? {
                label: t("frame.teams"),
                go: () => {
                  open(undefined);
                  teams();
                },
              }
            : { label: t("menu.mybots"), go: () => open(undefined) },
          about: participants.data?.find((one) => one.id === selected)?.role,
          skills: (counted) =>
            skills && (
              <SkillsOfBot
                from={skills}
                bot={opened}
                called={names(selected)}
                about={
                  participants.data?.find((one) => one.id === selected)?.role ??
                  ""
                }
                registrations={core.registrations}
                counted={counted}
              />
            ),
        }
      }
    >
      {left.has(selected) && (
        <p className="text-xs text-muted-foreground">{t("botList.leftLine")}</p>
      )}
      {org && <BotSeatAsk key={org.id} core={core} org={org} bot={selected} />}
    </BotProfile>
  );
  const here = notSetUp && core.linux && <HereBanner port={core.linux} />;
  const above =
    here || (botsApart && core.linux && <SpaceNotice port={core.linux} />);
  // A bot that is no longer listed is said so in a panel beside the
  // list.
  if (opened) return <PageScroll name={opened.name}>{profile}</PageScroll>;
  return (
    <>
      {notice}
      {noBots && !here && (
        <p className="px-4 pt-3 text-sm text-muted-foreground md:px-10">
          {noBots}
        </p>
      )}
      <BotTable
        far={far.bots}
        chat={chat}
        title={t("menu.mybots")}
        above={above}
        rows={rows}
        chosen={selected}
        choose={open}
        held={{ org: "", screen: "botList" }}
        core={core}
        changed={changed}
        newBot={noBots ? undefined : newBot}
        remove={(bot) => {
          setRemoving(bot.name);
          open(bot.name);
        }}
      >
        {profile}
      </BotTable>
    </>
  );
}

import { BotsTable, type Row, usePicked } from "@garam/design/bots/table";
import { ScreenAction, ScreenHead } from "@garam/design/components/screen-head";
import { Button } from "@garam/design/ui/button";
import { type HeldAbout, useHeldScroll } from "@garam/design/hooks/use-held";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@garam/design/ui/dropdown-menu";
import { EllipsisIcon, PauseIcon, PlayIcon } from "lucide-react";
import { type ReactNode, useState } from "react";

import { PlaceTag as Tag } from "@garam/design/bots/profile";
import { FarAvatar, farStatus } from "../far/FarFace";
import { type FarBot, isFar } from "../far/useFars";
import { PlaceTag } from "./BotProfile";
import { StatusMark } from "@garam/design/components/status-mark";
import { BotWords } from "./BotWords";
import { StarMark, useFavorites } from "../components/favorites";
import { NotIsolated, useUnisolated } from "./NotIsolated";
import { HubAvatar } from "../components/HubAvatar";
import { useT } from "../i18n";
import { message } from "../lib/message";
import { type Bot, type Core, StopMode } from "../core/place";

// One bot as the Bots screen lists it, wherever it runs.
export type BotRow = {
  // The bot's name on this PC, its GRN on a cluster, or the id of a
  // request to join an organization.
  id: string;
  name: string;
  avatar: string;
  // How it is: the word, and the dot drawn before it.
  word: string;
  dot: ReactNode;
  // The company and model it runs on, in words.
  ai: string;
  // The cluster it runs on; absent for this PC.
  where?: string;
  // What else is said of the bot beside its name.
  note?: string;
  // The bot of this PC the row is, which Start and Pause reach.
  bot?: Bot;
  // What the bot does and did, as rows under its line.
  works?: Row["works"];
};

// The one menu of a bot of this PC, on its row and on its own page.
export function BotMenu({
  name,
  bot,
  working,
  start,
  pause,
  remove,
  chat,
}: {
  name: string;
  bot: Bot;
  working?: boolean;
  start: () => void;
  pause: () => void;
  remove: () => void;
  // Given on a bot's own page, whose narrow bar has no room beside the
  // name for the button.
  chat?: () => void;
}) {
  const t = useT();
  const paused = bot.stopped || bot.stopping;
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button
          data-more
          variant="ghost"
          size="icon-sm"
          aria-label={t("bots.actions", { name })}
        >
          <EllipsisIcon aria-hidden />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-auto min-w-44">
        {chat && (
          <DropdownMenuItem onSelect={chat}>{t("menu.chat")}</DropdownMenuItem>
        )}
        <DropdownMenuItem disabled={working} onSelect={paused ? start : pause}>
          {t(paused ? "bots.start" : "botScreen.pauseButton")}
        </DropdownMenuItem>
        <DropdownMenuItem variant="destructive" onSelect={remove}>
          {t("bots.delete")}
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

// The Bots screen (ADR-0365): every bot at once, how each is, which AI
// runs it and where, with several chosen to start or pause together. A
// bot is opened in its profile, which children draw beside the list;
// there is no chat here.
export function BotTable({
  title,
  rows,
  chosen,
  choose,
  held,
  core,
  changed,
  above,
  below,
  more,
  newBot,
  remove,
  children,
  far = [],
  chat,
}: {
  // The bots of the owner's other PCs, which are only chatted with here.
  far?: readonly FarBot[];
  chat?: (id: string) => void;
  title: string;
  rows: BotRow[];
  // The row whose profile is open.
  chosen?: string;
  choose: (id: string) => void;
  // What the list's scroll is held by.
  held: HeldAbout;
  core: Pick<Core, "start" | "stop" | "daemonStatus">;
  // A bot was started or paused: the list is read again.
  changed: () => void;
  // What the screen says above the list.
  above?: ReactNode;
  // What the screen says under the list.
  below?: ReactNode;
  // The title row's ⋯, where the screen has one.
  more?: ReactNode;
  // Given where the screen makes bots.
  newBot?: () => void;
  // Asks to delete a bot of this PC.
  remove: (bot: Bot) => void;
  children?: ReactNode;
}) {
  const scrolled = useHeldScroll(held);
  const t = useT();
  const [working, setWorking] = useState(false);
  const [failures, setFailures] = useState<string[]>([]);
  const all: (BotRow & { of?: FarBot })[] = [
    ...rows,
    ...far.map((of) => ({
      of,
      id: of.id,
      name: of.bot.Name,
      avatar: of.id,
      word: !of.pc.On
        ? t("far.pcOff", { name: of.pc.Name })
        : of.bot.Working
          ? of.bot.Doing || t("work.working")
          : t("team.status.online"),
      dot: <StatusMark kind="bot" status={farStatus(of)} label="" />,
      ai: "",
      where: of.pc.Name,
    })),
  ];
  const unisolated = useUnisolated(core);
  const [favorites, others] = useFavorites("bot", all);
  // The starred first; with none, one group without a heading.
  const groups = favorites.length
    ? [
        { label: t("star.favorites"), rows: favorites, starred: true },
        ...(others.length
          ? [{ label: t("star.others"), rows: others, starred: false }]
          : []),
      ]
    : [{ label: undefined, rows: all, starred: false }];
  const [picked, setPicked] = usePicked(
    rows.filter((row) => row.bot).map((row) => row.id),
  );
  const bots = rows
    .filter((row) => row.bot && picked.has(row.id))
    .map((row) => row.bot!);
  const toStart = bots.filter((bot) => bot.stopped || bot.stopping);
  const toPause = bots.filter((bot) => !bot.stopped && !bot.stopping);
  // What the last start or pause could not do is about the bots picked
  // then; a new choice drops it.
  const repick = (next: ReadonlySet<string>) => {
    setPicked(next);
    setFailures([]);
  };
  // Runs act on each bot at once and says each that failed.
  const each = async (
    list: Bot[],
    act: (bot: Bot) => Promise<string | undefined>,
  ) => {
    setWorking(true);
    setFailures([]);
    const results = await Promise.allSettled(list.map(act));
    setFailures(
      results.flatMap((result, at) => {
        const name = list[at].name;
        if (result.status === "rejected")
          return [
            t("bots.failed", { name, reason: message(result.reason, t) }),
          ];
        return result.value
          ? [t("bots.failed", { name, reason: result.value })]
          : [];
      }),
    );
    setWorking(false);
    changed();
  };
  const startBots = (list: Bot[]) =>
    void each(list, async (bot) => {
      const answer = await core.start(bot.name);
      return answer.notReconnected ? t("place.notReconnected") : undefined;
    });
  // A pause waits for the task in hand, as Pause's first choice does.
  const pauseBots = (list: Bot[]) =>
    void each(list, async (bot) => {
      const answer = await core.stop(bot.name, StopMode.StopAfterCurrent);
      return answer.afterCurrentUnsupported ? t("pause.tooOld") : undefined;
    });
  // The one menu of a row, which its ⋯, a right click and a long press
  // open. Only a bot of this PC has anything to do from here.
  const menu = (row: BotRow) => {
    const bot = row.bot;
    if (!bot) return undefined;
    return (
      <BotMenu
        name={row.name}
        bot={bot}
        working={working}
        start={() => startBots([bot])}
        pause={() => pauseBots([bot])}
        remove={() => remove(bot)}
      />
    );
  };
  return (
    <div className="relative flex min-h-0 flex-1">
      <div
        ref={scrolled}
        className="flex min-w-0 flex-1 flex-col gap-6 overflow-y-auto px-4 pb-7.5 md:px-10 md:pt-7.5"
      >
        <ScreenHead title={title} count={all.length}>
          {more}
          {newBot && (
            <ScreenAction onClick={newBot} className="font-[550]">
              {t("chat.newBot")}
            </ScreenAction>
          )}
        </ScreenHead>
        {above}
        <BotWords>
          <BotsTable
            groups={groups.map((group) => ({
              label: group.label,
              rows: group.rows.map((row) => ({
                id: row.id,
                name: row.name,
                avatar: row.of ? (
                  <FarAvatar of={row.of} size={28} />
                ) : (
                  <HubAvatar id={row.avatar} size={28} />
                ),
                mark: (
                  <>
                    {group.starred && <StarMark />}
                    {row.bot && unisolated.has(row.bot.name) && <NotIsolated />}
                  </>
                ),
                note: row.note,
                dot: row.dot,
                word: row.word,
                ai: row.ai,
                place: row.of ? (
                  <Tag place="pc" title={row.where} label={row.of.pc.Name} />
                ) : (
                  (row.bot || row.where !== undefined) && (
                    <PlaceTag where={row.where} />
                  )
                ),
                where:
                  row.where ?? (row.bot ? t("place.personalPc") : undefined),
                pickable: !!row.bot,
                works: row.works,
                menu: menu(row),
              })),
            }))}
            chosen={chosen}
            choose={(id) => (isFar(id) ? chat?.(id) : choose(id))}
            selection={{
              picked,
              pick: repick,
              actions: (
                <>
                  <Button
                    size="sm"
                    variant="outline"
                    disabled={working || !toStart.length}
                    onClick={() => startBots(toStart)}
                  >
                    <PlayIcon aria-hidden />
                    {t("bots.start")}
                  </Button>
                  <Button
                    size="sm"
                    variant="outline"
                    disabled={working || !toPause.length}
                    onClick={() => pauseBots(toPause)}
                  >
                    <PauseIcon aria-hidden />
                    {t("botScreen.pauseButton")}
                  </Button>
                </>
              ),
            }}
            status={failures.map((line) => (
              <p key={line} role="alert" className="text-xs text-danger">
                {line}
              </p>
            ))}
          />
        </BotWords>
        {below}
      </div>
      {children}
    </div>
  );
}

import { BotsTable, usePicked } from "@garam/design/bots/table";
import { Button } from "@garam/design/ui/button";
import { type HeldAbout, useHeldScroll } from "@garam/design/hooks/use-held";
import { PauseIcon, PlayIcon } from "lucide-react";
import { Fragment, type ReactNode, useState, useContext } from "react";

import { PlaceTag } from "./BotProfile";
import { BotWords } from "./BotWords";
import { StarMark, useFavorites } from "./favorites";
import { HubAvatar } from "./HubAvatar";
import { useT } from "./i18n";
import { InColumn, ListSlot } from "./ListColumn";
import { message } from "./message";
import { type Bot, type Core, StopMode } from "./place";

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
};

// The Bots screen (ADR-0365): every bot at once, how each is, which AI
// runs it and where, with several chosen to start or pause together. A
// bot is opened in its profile, which children draw beside the list;
// there is no chat here. The list also folds out under the menu's row.
export function BotTable({
  title,
  rows,
  chosen,
  choose,
  held,
  core,
  changed,
  above,
  newBot,
  children,
}: {
  title: string;
  rows: BotRow[];
  // The row whose profile is open.
  chosen?: string;
  choose: (id: string) => void;
  // What the list's scroll is held by.
  held: HeldAbout;
  core: Pick<Core, "start" | "stop">;
  // A bot was started or paused: the list is read again.
  changed: () => void;
  // What the screen says above the list.
  above?: ReactNode;
  // Given where the screen makes bots.
  newBot?: () => void;
  children?: ReactNode;
}) {
  const scrolled = useHeldScroll(held);
  const t = useT();
  const [working, setWorking] = useState(false);
  const [failures, setFailures] = useState<string[]>([]);
  const [favorites, others] = useFavorites("bot", rows);
  // The starred first; with none, one group without a heading.
  const groups = favorites.length
    ? [
        { label: t("star.favorites"), rows: favorites, starred: true },
        ...(others.length
          ? [{ label: t("star.others"), rows: others, starred: false }]
          : []),
      ]
    : [{ label: undefined, rows, starred: false }];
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
  const start = () =>
    void each(toStart, async (bot) => {
      await core.start(bot.name);
      return undefined;
    });
  // A pause waits for the task in hand, as Pause's first choice does.
  const pause = () =>
    void each(toPause, async (bot) => {
      const answer = await core.stop(bot.name, StopMode.StopAfterCurrent);
      return answer.afterCurrentUnsupported ? t("pause.tooOld") : undefined;
    });
  const listed = useContext(ListSlot);
  return (
    <div className="flex min-h-0 flex-1">
      {/* Under the menu's row alone: beside the table it would say
          the same twice. */}
      {listed && (
        <InColumn>
          {/* The table below opens the same profiles, so a row here is
              no second stop in the tab order. */}
          <nav aria-label={title} className="flex shrink-0 flex-col">
            {groups.map((group) => (
              <Fragment key={group.label ?? ""}>
                {group.label && (
                  <p className="px-2 py-1 text-caption text-muted-foreground">
                    {group.label}
                  </p>
                )}
                <ul aria-label={group.label} className="flex flex-col gap-0.5">
                  {group.rows.map((row) => (
                    <li key={row.id}>
                      <button
                        type="button"
                        tabIndex={-1}
                        onClick={() => choose(row.id)}
                        aria-current={row.id === chosen || undefined}
                        className={`flex w-full items-center gap-2 min-h-8 rounded-md px-2 py-1 text-left text-sm transition-colors hover:bg-sidebar-accent ${row.id === chosen ? "bg-sidebar-accent font-medium" : ""}`}
                      >
                        <HubAvatar id={row.avatar} size={20} />
                        <span className="min-w-0 flex-1 truncate">
                          {row.name}
                        </span>
                        {group.starred && <StarMark />}
                        {row.dot}
                        <span className="sr-only">{row.word}</span>
                      </button>
                    </li>
                  ))}
                </ul>
              </Fragment>
            ))}
          </nav>
        </InColumn>
      )}
      <div
        ref={scrolled}
        className="flex min-w-0 flex-1 flex-col gap-4 overflow-y-auto px-8 py-7"
      >
        <div className="flex items-center gap-3">
          <h1 className="screen-title">{title}</h1>
          <span className="mt-1.5 text-muted-foreground">{rows.length}</span>
          {newBot && (
            <Button variant="outline" className="ml-auto" onClick={newBot}>
              {t("chat.newBot")}
            </Button>
          )}
        </div>
        {above}
        <BotWords>
          <BotsTable
            groups={groups.map((group) => ({
              label: group.label,
              rows: group.rows.map((row) => ({
                id: row.id,
                name: row.name,
                avatar: <HubAvatar id={row.avatar} size={32} />,
                mark: group.starred && <StarMark />,
                note: row.note,
                dot: row.dot,
                word: row.word,
                ai: row.ai,
                place: (row.bot || row.where !== undefined) && (
                  <PlaceTag where={row.where} />
                ),
                pickable: !!row.bot,
              })),
            }))}
            chosen={chosen}
            choose={choose}
            selection={{
              picked,
              pick: repick,
              actions: (
                <>
                  <Button
                    size="sm"
                    variant="outline"
                    disabled={working || !toStart.length}
                    onClick={start}
                  >
                    <PlayIcon aria-hidden />
                    {t("bots.start")}
                  </Button>
                  <Button
                    size="sm"
                    variant="outline"
                    disabled={working || !toPause.length}
                    onClick={pause}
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
      </div>
      {children}
    </div>
  );
}

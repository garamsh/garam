import { Button } from "@garam/design/ui/button";
import { type HeldAbout, useHeldScroll } from "@garam/design/hooks/use-held";
import { PauseIcon, PlayIcon } from "lucide-react";
import { Fragment, type ReactNode, useEffect, useRef, useState } from "react";

import { PlaceTag } from "./BotProfile";
import { StarMark, useFavorites } from "./favorites";
import { HubAvatar } from "./HubAvatar";
import { useT } from "./i18n";
import { InColumn } from "./ListColumn";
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
  children?: ReactNode;
}) {
  const scrolled = useHeldScroll(held);
  const t = useT();
  const [picked, setPicked] = useState<ReadonlySet<string>>(new Set());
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
  const pickable = rows.filter((row) => row.bot);
  // A bot no longer listed is no longer picked, so one deleted and
  // made again under its name comes back unpicked.
  const listed = pickable.map((row) => row.id).join("\n");
  useEffect(() => {
    const ids = new Set(listed.split("\n"));
    setPicked((now) =>
      [...now].every((id) => ids.has(id))
        ? now
        : new Set([...now].filter((id) => ids.has(id))),
    );
  }, [listed]);
  const bots = pickable
    .filter((row) => picked.has(row.id))
    .map((row) => row.bot!);
  const all = pickable.length > 0 && bots.length === pickable.length;
  const toStart = bots.filter((bot) => bot.stopped || bot.stopping);
  const toPause = bots.filter((bot) => !bot.stopped && !bot.stopping);
  // What the last start or pause could not do is about the bots picked
  // then; a new choice drops it.
  const repick = (next: ReadonlySet<string>) => {
    setPicked(next);
    setFailures([]);
  };
  const pick = (id: string, on: boolean) => {
    const next = new Set(picked);
    if (on) next.add(id);
    else next.delete(id);
    repick(next);
  };
  // Some picked and not all: the box over the list says so.
  const pickAll = useRef<HTMLInputElement>(null);
  useEffect(() => {
    if (pickAll.current)
      pickAll.current.indeterminate = bots.length > 0 && !all;
  });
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
  return (
    <div className="flex min-h-0 flex-1">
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
      <div
        ref={scrolled}
        className="flex min-w-0 flex-1 flex-col gap-4 overflow-y-auto px-8 py-7"
      >
        <div className="flex items-center gap-3">
          <h1 className="screen-title">{title}</h1>
          <span className="mt-1.5 text-muted-foreground">{rows.length}</span>
        </div>
        {above}
        {bots.length > 0 && (
          <div
            role="toolbar"
            aria-label={t("bots.picked", { count: bots.length })}
            className="flex h-11 max-w-5xl items-center gap-2 rounded-xl border bg-muted pr-2 pl-4"
          >
            <span className="mr-1.5 text-sm font-semibold">
              {t("bots.picked", { count: bots.length })}
            </span>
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
            <span className="flex-1" />
            <Button size="sm" variant="ghost" onClick={() => repick(new Set())}>
              {t("bots.clear")}
            </Button>
          </div>
        )}
        {failures.map((line) => (
          <p key={line} role="alert" className="text-xs text-danger">
            {line}
          </p>
        ))}
        <table className="w-full max-w-5xl border-collapse text-sm">
          <thead>
            <tr className="h-9 border-b text-left text-[13px] text-muted-foreground">
              <th className="w-10 px-3 font-medium">
                {pickable.length > 0 && (
                  <input
                    ref={pickAll}
                    type="checkbox"
                    aria-label={t("bots.pickAll")}
                    checked={all}
                    onChange={(event) =>
                      repick(
                        new Set(
                          event.target.checked
                            ? pickable.map((row) => row.id)
                            : [],
                        ),
                      )
                    }
                    className="size-4 accent-primary"
                  />
                )}
              </th>
              <th className="px-3 font-medium">{t("bots.name")}</th>
              <th className="px-3 font-medium">{t("bots.state")}</th>
              <th className="px-3 font-medium">{t("bots.ai")}</th>
              <th className="px-3 font-medium">{t("bots.where")}</th>
            </tr>
          </thead>
          {groups.map((group) => (
            <tbody key={group.label ?? ""}>
              {group.label && (
                <tr className="border-b">
                  <th
                    colSpan={5}
                    scope="colgroup"
                    className="px-3 pt-4 pb-1 text-left text-caption font-medium text-muted-foreground"
                  >
                    {group.label}
                  </th>
                </tr>
              )}
              {group.rows.map((row) => (
                <tr
                  key={row.id}
                  className={`h-13 border-b ${row.id === chosen ? "bg-muted/50" : ""}`}
                >
                  <td className="px-3">
                    {row.bot && (
                      <input
                        type="checkbox"
                        aria-label={t("bots.pick", { name: row.name })}
                        checked={picked.has(row.id)}
                        onChange={(event) => pick(row.id, event.target.checked)}
                        className="size-4 accent-primary"
                      />
                    )}
                  </td>
                  <td className="px-3">
                    <button
                      type="button"
                      onClick={() => choose(row.id)}
                      aria-current={row.id === chosen || undefined}
                      className="mr-2 inline-flex items-center gap-2.5 rounded-md py-1 pr-2 align-middle font-medium hover:underline"
                    >
                      <HubAvatar id={row.avatar} size={32} />
                      {row.name}
                      {group.starred && <StarMark />}
                    </button>
                    {row.note && (
                      <span className="inline-flex h-5 shrink-0 items-center rounded-full bg-muted px-2 align-middle text-xs font-medium text-muted-foreground">
                        {row.note}
                      </span>
                    )}
                  </td>
                  <td className="px-3">
                    <span className="flex items-center gap-1.5 whitespace-nowrap">
                      {row.dot}
                      {row.word}
                    </span>
                  </td>
                  <td className="px-3 text-muted-foreground">{row.ai}</td>
                  <td className="px-3">
                    <PlaceTag where={row.where} />
                  </td>
                </tr>
              ))}
            </tbody>
          ))}
        </table>
      </div>
      {children}
    </div>
  );
}

import { BotIcon } from "lucide-react";

import { useApp } from "./app-context";
import { ago, useT } from "./i18n";
import {
  block,
  BOTS,
  ME,
  type Page,
  plain,
  sheetFor,
  type State,
} from "./model";
import { Face, useName } from "./People";
import { useStore } from "./store";

// The pages a bot wrote in or changed a value of, the latest first.
function workOf(state: State, bot: string): Page[] {
  return Object.values(state.pages)
    .filter(
      (p) =>
        !p.trashed &&
        (p.blocks.some((b) => b.by === bot || b.bot?.who === bot) ||
          Object.values(p.valueBy).includes(bot)),
    )
    .sort((a, b) => b.at - a.at);
}

// The items handed to a bot: any page whose person value names it.
function assignedTo(state: State, bot: string): Page[] {
  return Object.values(state.pages).filter(
    (p) =>
      !p.trashed &&
      sheetFor(state, p).some(
        (d) => d.kind === "person" && p.values[d.id] === bot,
      ),
  );
}

// The bots as colleagues: what each is doing now and the pages it
// worked on last, each a click away.
export function BotsScreen() {
  const { t } = useT();
  const { state, act } = useStore();
  const app = useApp();
  const name = useName();
  const line = (p: Page, right: React.ReactNode) => (
    <li key={p.id}>
      <button
        type="button"
        onClick={() => app.go(p.id)}
        className="flex h-8 w-full items-center gap-2 rounded-md px-1.5 text-left text-sm hover:bg-muted touch:h-11"
      >
        <span className="min-w-0 flex-1 truncate">
          {p.title || t("untitled")}
        </span>
        <span className="text-xs text-muted-foreground">{right}</span>
      </button>
    </li>
  );

  // The last lines of the page a bot is on, as the page has them: three
  // of its work, or one of its own page where it has no work.
  const tail = (p?: Page, n = 3) => {
    const lines = (p?.blocks ?? [])
      .map((b) => plain(b.text).trim())
      .filter(Boolean)
      .slice(-n);
    if (!p || !lines.length) return null;
    return (
      <button
        type="button"
        onClick={() => app.go(p.id)}
        className="mt-2 block w-full rounded-md border-l-2 border-border px-3 py-1 text-left text-sm text-muted-foreground hover:bg-muted touch:min-h-11"
      >
        <span className="block text-xs font-medium">
          {p.title || t("untitled")}
        </span>
        {lines.map((l, i) => (
          <span key={i} className="block truncate">
            {l}
          </span>
        ))}
      </button>
    );
  };

  return (
    <div className="mx-auto w-full max-w-[40.5rem] px-6 pt-24 pb-24 max-md:pt-14 pointer:pl-16">
      <h1 className="screen-title pb-4">{t("menu.bots")}</h1>
      <ul className="flex flex-col gap-8">
        {BOTS.map((bot) => {
          const home = Object.values(state.pages).find(
            (p) => p.home === bot.id && !p.trashed,
          );
          const assigned = assignedTo(state, bot.id);
          const work = workOf(state, bot.id).filter(
            (p) => p.id !== home?.id && !assigned.includes(p),
          );
          const now = Object.values(state.pages).find((p) =>
            p.blocks.some(
              (b) => b.bot?.who === bot.id && b.bot.state === "working",
            ),
          );
          const statusOf = (p: Page) => {
            const d = sheetFor(state, p).find((x) => x.kind === "status");
            const v = d && p.values[d.id];
            return typeof v === "string"
              ? t(`status.${v}` as "status.done")
              : t("noStatus");
          };
          // What the bot is doing, read from the work handed to it, so
          // the line and the list under it never disagree: writing
          // now, else an item in progress, else one waiting on a
          // person, else free.
          const valueOf = (p: Page) => {
            const d = sheetFor(state, p).find((x) => x.kind === "status");
            return d && p.values[d.id];
          };
          const stateLine = () => {
            const title = (p: Page) => p.title || t("untitled");
            if (now) return t("bots.workingOn", { page: title(now) });
            const doing = assigned.find((p) => valueOf(p) === "doing");
            if (doing) return t("bots.doing", { page: title(doing) });
            const review = assigned.find((p) => valueOf(p) === "review");
            if (review) return t("bots.review", { page: title(review) });
            const waiting = assigned.find((p) => valueOf(p) === "waiting");
            if (waiting) return t("bots.waiting", { page: title(waiting) });
            return t("bots.idle");
          };
          return (
            <li key={bot.id} className="flex gap-3">
              <Face id={bot.id} size={40} />
              <div className="min-w-0 flex-1">
                <div className="flex items-center gap-2">
                  <p className="font-medium">{name(bot.id)}</p>
                  <button
                    type="button"
                    onClick={() => {
                      // A new page that opens on the bot's ask, as / Bot
                      // on a blank page would.
                      const id = act.createPage(null, {
                        blocks: [
                          block("bot", "", ME, {
                            bot: { who: bot.id, ask: "", state: "asking" },
                          }),
                        ],
                      });
                      app.go(id);
                    }}
                    className="ml-auto flex h-8 items-center gap-1 rounded-md px-2 text-sm text-muted-foreground hover:bg-muted hover:text-foreground touch:h-11"
                  >
                    <BotIcon className="size-4" />
                    {t("bots.hand")}
                  </button>
                  {home && (
                    <button
                      type="button"
                      onClick={() => app.go(home.id)}
                      className="flex h-8 items-center rounded-md px-2 text-sm text-muted-foreground underline-offset-2 hover:bg-muted hover:text-foreground hover:underline touch:h-11"
                    >
                      {t("bots.home")}
                    </button>
                  )}
                </div>
                <p className="text-sm text-muted-foreground">{stateLine()}</p>
                {tail(
                  now ??
                    assigned.find((p) => valueOf(p) === "doing") ??
                    work[0],
                ) ?? tail(home, 1)}
                <p className="mt-3 text-xs font-medium text-muted-foreground">
                  {t("bots.assigned")}
                </p>
                {assigned.length === 0 ? (
                  <p className="px-1.5 py-1 text-sm text-muted-foreground">
                    {t("bots.none")}
                  </p>
                ) : (
                  <ul className="flex flex-col">
                    {assigned.map((p) => line(p, statusOf(p)))}
                  </ul>
                )}
                {work.length > 0 && (
                  <ul className="mt-1 flex flex-col">
                    {work.slice(0, 3).map((p) => line(p, ago(t, p.at)))}
                  </ul>
                )}
              </div>
            </li>
          );
        })}
      </ul>
    </div>
  );
}

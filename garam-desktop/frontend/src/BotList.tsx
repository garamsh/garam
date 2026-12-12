import { Button } from "@garam/design/ui/button";
import { MonitorIcon } from "lucide-react";
import type { ReactNode } from "react";

import { Dot } from "./Dot";
import { HubAvatar } from "./HubAvatar";
import { useFormat, useT } from "./i18n";
import { InColumn } from "./ListColumn";
import type { Bot } from "./place";
import { clock, stateOf } from "./state";

// The bots of this PC down the left, New bot above them, and the
// chosen bot's screen to the right. Where the PC holds none, what to
// do instead.
export function BotList({
  bots,
  selected,
  open,
  newBot,
  empty,
  children,
}: {
  bots: Bot[];
  selected?: string;
  open: (name: string) => void;
  newBot: () => void;
  // What follows the title where the PC holds no bot.
  empty: { detail: string; action?: ReactNode };
  children: ReactNode;
}) {
  const t = useT();
  const format = useFormat();
  if (!bots.length) {
    return (
      <>
        <div className="flex items-center gap-4 pt-2">
          <span
            aria-hidden
            className="flex size-11 shrink-0 items-center justify-center rounded-full bg-muted text-muted-foreground"
          >
            <MonitorIcon className="size-5" />
          </span>
          <div className="min-w-0">
            <h1 className="text-2xl font-bold tracking-tight">
              {t("botList.none")}
            </h1>
            <p className="text-sm text-muted-foreground">{empty.detail}</p>
          </div>
        </div>
        <Button className="self-start" onClick={newBot}>
          {t("chat.newBot")}
        </Button>
        {empty.action}
      </>
    );
  }
  return (
    <div className="flex items-start gap-6">
      <InColumn>
        <nav
          aria-label={t("chat.bots")}
          className="sticky top-0 flex w-60 shrink-0 flex-col gap-2"
        >
          <ul className="flex flex-col gap-0.5">
            {bots.map((bot) => {
              const state = stateOf(bot, t, (at) => clock(at, format.time));
              return (
                <li key={bot.name}>
                  <button
                    type="button"
                    onClick={() => open(bot.name)}
                    aria-current={bot.name === selected || undefined}
                    className={`flex w-full items-center gap-3 rounded-lg px-2 py-2 text-left hover:bg-muted/50 ${bot.name === selected ? "bg-muted" : ""}`}
                  >
                    <HubAvatar id={bot.name} size={28} />
                    <span className="block min-w-0 flex-1">
                      <span className="block truncate text-sm font-semibold">
                        {bot.name}
                      </span>
                      {bot.role && (
                        <span className="block truncate text-xs text-muted-foreground">
                          {bot.role}
                        </span>
                      )}
                    </span>
                    <Dot kind={state.kind} />
                    <span className="sr-only">{t(`state.${state.kind}`)}</span>
                  </button>
                </li>
              );
            })}
          </ul>
        </nav>
      </InColumn>
      <div className="flex min-w-0 flex-1 flex-col gap-4">{children}</div>
    </div>
  );
}

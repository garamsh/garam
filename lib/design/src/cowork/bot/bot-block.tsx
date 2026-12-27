import { useEffect, useState } from "react";

import { cn } from "../../lib/class-names";
import { placeCaret } from "../editor/caret";
import { useTyping } from "../editor/typing";
import { Face, useName, useT } from "../env/env";
import type { Block } from "../port/model";

// What a bot's line asks of the app around it: the bots a person may
// ask, handing one the ask, and taking its work back.
export interface BotBlockActions {
  // The bots a task may be handed to, in the order the name's button
  // goes through them.
  bots: string[];
  // Hands the ask to the bot; it then writes into the page.
  ask: (blockId: string, who: string, ask: string) => void;
  // Takes back what the bot changed in the task that began at the
  // version made at `since`.
  takeBack: (who: string, since: number) => void;
  // When the task of the bot that ended at `doneAt` began (the time of
  // its start version), if the page still has it.
  taskStart: (who: string, doneAt: number | undefined) => number | undefined;
}

// Puts the caret at the end of the line above a block, or in the title
// where the block was the first: where a person was writing before the
// bot's field took the focus.
export function focusAbove(
  blocks: Block[],
  blockId: string,
  title: () => void,
) {
  const at = blocks.findIndex((x) => x.id === blockId);
  const above = blocks.slice(0, Math.max(at, 0)).reverse();
  requestAnimationFrame(() => {
    for (const x of above) {
      const el = document.querySelector<HTMLElement>(
        `[data-block="${x.id}"] [contenteditable=true]`,
      );
      if (el) {
        el.focus();
        placeCaret(el, "end");
        return;
      }
    }
    title();
  });
}

// Where a bot is asked: one field under the bot's face. The bot is the
// first one until its name is clicked. Once asked, the line shows the
// bot working and then done, with a way to take its work back.
export function BotBlock({
  b,
  patch,
  close,
  actions,
}: {
  b: Block;
  patch: (change: Partial<Block>) => void;
  // Closes the field, which holds no ask.
  close: () => void;
  actions: BotBlockActions;
}) {
  const { t } = useT();
  const name = useName();
  const [ask, setAsk] = useState("");
  const bot = b.bot!;
  const progress = useTyping().progress[b.id];
  // A bot's line offers to take its task back: in sight for six seconds
  // after the task ends, and after that on the line's hover or focus,
  // and always on a touch screen.
  const [now, setNow] = useState(Date.now);
  const doneAt = bot.doneAt;
  const recent = doneAt !== undefined && now - doneAt < 6000;
  useEffect(() => {
    if (doneAt === undefined) return;
    const left = 6000 - (Date.now() - doneAt);
    if (left <= 0) return;
    const timer = setTimeout(() => setNow(Date.now()), left + 20);
    return () => clearTimeout(timer);
  }, [doneAt]);

  if (bot.state === "asking")
    return (
      <div className="my-1 flex items-center gap-2 rounded-lg bg-muted/50 px-2 py-1.5">
        <button
          type="button"
          title={t("botSwitch", { bot: name(bot.who) })}
          aria-label={t("botSwitch", { bot: name(bot.who) })}
          onClick={() => {
            const all = actions.bots;
            const next = all[(all.indexOf(bot.who) + 1) % all.length];
            if (next) patch({ bot: { ...bot, who: next } });
          }}
          className="flex size-8 shrink-0 items-center justify-center rounded-full hover:bg-muted touch:size-11"
        >
          <Face id={bot.who} size={26} />
        </button>
        <input
          autoFocus
          value={ask}
          onChange={(e) => setAsk(e.target.value)}
          onKeyDown={(e) => {
            if (e.nativeEvent.isComposing || e.keyCode === 229) return;
            if (e.key === "Enter" && ask.trim()) {
              e.preventDefault();
              actions.ask(b.id, bot.who, ask.trim());
              return;
            }
            // Escape with words in the field only leaves it, so the ask
            // is not lost; an empty field closes.
            const empty =
              e.key === "Escape" ? !ask : e.key === "Backspace" && !ask;
            if (e.key === "Escape" || empty) {
              e.preventDefault();
              if (empty) close();
            }
          }}
          placeholder={t("askBot", { bot: name(bot.who) })}
          aria-label={t("askBot", { bot: name(bot.who) })}
          className="h-8 flex-1 bg-transparent text-base outline-none placeholder:text-muted-foreground"
        />
      </div>
    );
  const since =
    bot.state === "done" ? actions.taskStart(bot.who, doneAt) : undefined;
  return (
    <p
      className={cn(
        "my-0.5 flex items-center gap-1.5 text-xs text-muted-foreground",
        bot.state === "working" && "animate-pulse",
      )}
    >
      <Face id={bot.who} size={16} />
      {bot.state === "working"
        ? progress && progress.at > 0
          ? `${t("botWorking", { bot: name(bot.who) })}, ${progress.at}/${progress.of}${t("lineUnit")}`
          : t("botWorking", { bot: name(bot.who) })
        : `${t("botDone", { bot: name(bot.who) })}, ${t("botLines", { n: bot.lines ?? 0 })}, “${bot.ask}”`}
      {since !== undefined && (
        <button
          type="button"
          onClick={() => actions.takeBack(bot.who, since)}
          className={cn(
            "-my-1.5 inline-flex min-h-7 items-center rounded px-2 font-medium underline underline-offset-2 transition-opacity duration-150 hover:bg-muted hover:text-foreground touch:min-h-11",
            !recent &&
              "pointer:opacity-0 pointer:group-hover/row:opacity-100 pointer:focus-visible:opacity-100",
          )}
        >
          {t("undo")}
        </button>
      )}
    </p>
  );
}

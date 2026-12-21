import { cn } from "@garam/design/lib/utils";
import { useEffect, useState } from "react";

import { escapeHtml, placeCaret } from "./caret";
import { typing, useTyping } from "./typing";
import { type Lang, useT } from "./i18n";
import {
  type Block,
  block,
  BOTS,
  ME,
  type Page,
  plain,
  type PropDef,
  sheetFor,
} from "./model";
import { Face, useName } from "./People";
import { useApp } from "./app-context";
import { type Actions, useStore } from "./store";

const sleep = (ms: number) => new Promise((done) => setTimeout(done, ms));

// What a bot writes for an ask. The prototype has no model behind it:
// the lines are drawn from the ask and the page, so the way a bot
// writes into a page can be tried without a server.
function draft(
  ask: string,
  page: Page,
  lang: Lang,
): { type: Block["type"]; text: string; rows?: string[][] }[] {
  const ko = lang === "ko";
  const a = ask.toLowerCase();
  const title = page.title || (ko ? "이 페이지" : "this page");
  const has = (...w: string[]) => w.some((x) => a.includes(x));
  const written = page.blocks
    .map((b) => plain(b.text).trim())
    .filter((x) => x.length > 0)
    .slice(0, 3);
  const quoted = written.map((w) => (w.length > 24 ? `${w.slice(0, 22)}…` : w));
  // A table of the page's lines comes before a summary: "정리해 줘"
  // in an ask for a table is the table's.
  if (has("표", "table"))
    return [
      {
        type: "table",
        text: "",
        rows: [
          ko ? ["번호", "줄"] : ["No.", "Line"],
          ...page.blocks
            .map((b) => plain(b.text).trim())
            .filter((x) => x)
            .map((x, i) => [
              String(i + 1),
              x.length > 40 ? `${x.slice(0, 38)}…` : x,
            ])
            .slice(0, 8),
        ],
      },
    ];
  if (has("요약", "정리", "summar", "sum up"))
    return [
      { type: "h3", text: ko ? "요약" : "Summary" },
      ...(written.length
        ? written.map((w) => ({
            type: "bullet" as const,
            text: w.length > 60 ? `${w.slice(0, 58)}…` : w,
          }))
        : [
            {
              type: "bullet" as const,
              text: ko
                ? "아직 요약할 글이 없습니다."
                : "Nothing written to sum up yet.",
            },
          ]),
    ];
  if (has("할 일", "할일", "todo", "task", "체크"))
    return [
      {
        type: "todo",
        text: ko ? `${title}: 범위 확인` : `${title}: confirm the scope`,
      },
      {
        type: "todo",
        text: ko ? "담당과 마감 정하기" : "Settle who and by when",
      },
      {
        type: "todo",
        text: ko
          ? "끝나면 여기에 결과 남기기"
          : "Leave the outcome here when done",
      },
    ];
  if (has("회의", "안건", "meeting", "agenda"))
    return [
      { type: "h3", text: ko ? "안건" : "Agenda" },
      {
        type: "bullet",
        text: ko ? "지난번 할 일 확인" : "Last time's action items",
      },
      {
        type: "bullet",
        text: ko ? `${title} 진행 상황` : `Where ${title} stands`,
      },
      {
        type: "bullet",
        text: ko ? "다음 할 일과 담당" : "Next steps and owners",
      },
    ];
  // An ask no word catches is answered from the page itself: its
  // title and what is written on it.
  return [
    {
      type: "p",
      text: ko
        ? `“${ask}”: ${title}에는 지금 ${written.length ? `“${quoted.join("”, “")}” 같은 글이` : "쓴 글이"} ${written.length ? "있습니다" : "없습니다"}.`
        : `“${ask}”: ${title} ${written.length ? `holds “${quoted.join("”, “")}”` : "has nothing written yet"}.`,
    },
  ];
}

// A bot asked from a page writes into it line by line, as a person
// would, and marks the work's status and assignee as it goes.
export async function runBot(
  act: Actions,
  pageId: string,
  blockId: string,
  who: string,
  ask: string,
  lang: Lang,
  sheet: PropDef[],
) {
  const page = act.peek().pages[pageId];
  const status = sheet.find((d) => d.kind === "status");
  const assignee = sheet.find((d) => d.kind === "person");
  const ko = lang === "ko";
  // A task is one cause, named before and after, so a person can take
  // back the whole of it.
  act.setCause(who, ask);
  act.tagVersion(
    pageId,
    who,
    ko ? `작업 전: ${ask}` : `Before: ${ask}`,
    "start",
  );
  act.patchBlock(pageId, blockId, { bot: { who, ask, state: "working" } }, who);
  act.say(
    pageId,
    who,
    ko
      ? `“${ask}” 시작합니다. 이 페이지에 바로 씁니다.`
      : `Starting “${ask}”, writing on this page.`,
  );
  await sleep(450);
  if (status) act.setValue(pageId, status.id, "doing", who);
  if (assignee && !page.values[assignee.id])
    act.setValue(pageId, assignee.id, who, who);
  // One cursor goes down the page: each line is written character by
  // character, 30ms a character, 400ms at least and 900ms at most for a
  // line, then 180ms to the next. A table is written row by row, the
  // head first: each cell character by character, 400ms at most, and
  // 180ms between rows. Where the person asks for less motion the lines
  // arrive whole and the cursor stands on the last one.
  const still = matchMedia("(prefers-reduced-motion: reduce)").matches;
  let after = blockId;
  const lines = draft(ask, page, lang);
  const made: string[] = [];
  typing.progress(blockId, 0, lines.length);
  for (const [i, line] of lines.entries()) {
    const one = {
      ...block(line.type, escapeHtml(line.text), who),
      ...(line.rows ? { rows: line.rows } : {}),
      writing: who,
    };
    const typed = !still && !line.rows;
    const rows = !still ? line.rows : undefined;
    if (typed) typing.show(one.id, 0);
    if (rows) typing.cell(one.id, { row: 0, col: 0, chars: 0 });
    act.insertBlock(pageId, after, one, false);
    typing.moveCursor(one.id);
    typing.progress(blockId, i + 1, lines.length);
    after = one.id;
    made.push(one.id);
    if (typed) {
      const per = Math.max(1, Math.ceil(line.text.length / 30));
      const steps = Math.ceil(line.text.length / per);
      const wait = Math.max(30, Math.ceil(400 / Math.max(steps, 1)));
      for (let at = per; at < line.text.length; at += per) {
        await sleep(wait);
        typing.show(one.id, at);
      }
      await sleep(wait);
      typing.show(one.id, null);
    }
    if (rows) {
      for (const [row, cells] of rows.entries()) {
        if (lines.length === 1) typing.progress(blockId, row + 1, rows.length);
        for (const [col, text] of cells.entries()) {
          const per = Math.max(1, Math.ceil(text.length / 13));
          for (let chars = per; chars < text.length; chars += per) {
            typing.cell(one.id, { row, col, chars });
            await sleep(30);
          }
          typing.cell(one.id, { row, col, chars: text.length });
          await sleep(30);
        }
        if (row < rows.length - 1) await sleep(180);
      }
      // The cursor stays at the end of the last cell until it leaves.
    }
    if (!still) await sleep(180);
  }
  await sleep(still ? 1200 : 400);
  typing.leave();
  for (const id of made) typing.cell(id, null);
  typing.endProgress(blockId);
  typing.trail(made);
  for (const id of made)
    act.patchBlock(pageId, id, { writing: undefined }, who);
  // A bot's item ends waiting on a person, who hears of it once in
  // the Inbox: every finished task, whether or not the page keeps a
  // status, and whether or not the person is looking at it.
  if (status) act.setValue(pageId, status.id, "review", who);
  const titled = act.peek().pages[pageId]?.title || page.title;
  act.notify(
    who,
    titled
      ? ko
        ? `“${titled}” 확인해 주세요.`
        : `Please look over “${titled}”.`
      : ko
        ? `“${ask}”을 끝냈습니다. 확인해 주세요.`
        : `Finished “${ask}”. Please look it over.`,
    pageId,
  );
  act.patchBlock(
    pageId,
    blockId,
    {
      bot: {
        who,
        ask,
        state: "done",
        lines: lines.length,
        doneAt: Date.now(),
      },
    },
    who,
  );
  act.tagVersion(pageId, who, ko ? `작업 후: ${ask}` : `After: ${ask}`, "end");
  act.setCause(who, undefined);
  act.say(
    pageId,
    who,
    ko
      ? `다 썼습니다. ${lines.length}줄을 더했습니다.`
      : `Done: ${lines.length} lines added.`,
  );
}

// A bot asked from outside the page's text (its conversation, or a
// card handed to it): it puts its own line at the page's end, where
// it then writes, as it would from a / command.
export function askBot(
  act: Actions,
  pageId: string,
  who: string,
  ask: string,
  lang: Lang,
) {
  const state = act.peek();
  const page = state.pages[pageId];
  if (!page) return;
  // The bot's own line: its task, not the person's edit, so Ctrl+Z
  // leaves it and its version takes it back.
  const made = block("bot", "", who);
  made.bot = { who, ask, state: "asking" };
  act.insertBlock(pageId, page.blocks.at(-1)?.id ?? "", made, true);
  void runBot(act, pageId, made.id, who, ask, lang, sheetFor(state, page));
}

// The person keeps writing while the bot works: the caret goes to an
// empty line under the bot's, which the bot's lines go above.
export function writeOn(act: Actions, pageId: string, botBlock: string) {
  const page = act.peek().pages[pageId];
  const at = page.blocks.findIndex((x) => x.id === botBlock);
  const next = page.blocks[at + 1];
  let id = next?.id;
  if (!next || next.type !== "p" || next.text !== "") {
    const made = block("p", "", ME);
    act.insertBlock(pageId, botBlock, made, false);
    id = made.id;
  }
  requestAnimationFrame(() =>
    document
      .querySelector<HTMLElement>(`[data-block="${id}"] [contenteditable=true]`)
      ?.focus(),
  );
}

// Puts the caret at the end of the line above a block, or in the title
// where the block was the first: where a person was writing before the
// bot's field took the focus.
export function focusAbove(page: Page, blockId: string, title: () => void) {
  const at = page.blocks.findIndex((x) => x.id === blockId);
  const above = page.blocks.slice(0, Math.max(at, 0)).reverse();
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
// first one until its name is clicked.
export function BotBlock({ b }: { b: Block }) {
  const { t, lang } = useT();
  const { state, act } = useStore();
  const app = useApp();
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
  const page = Object.values(state.pages).find((p) =>
    p.blocks.some((x) => x.id === b.id),
  );
  if (!page) return null;
  const sheet = page.parent
    ? (state.pages[page.parent]?.sheet ?? [])
    : state.rootSheet;

  if (bot.state === "asking")
    return (
      <div className="my-1 flex items-center gap-2 rounded-lg bg-muted/50 px-2 py-1.5">
        <button
          type="button"
          title={t("botSwitch", { bot: name(bot.who) })}
          aria-label={t("botSwitch", { bot: name(bot.who) })}
          onClick={() => {
            const next =
              BOTS[(BOTS.findIndex((x) => x.id === bot.who) + 1) % BOTS.length];
            act.patchBlock(page.id, b.id, { bot: { ...bot, who: next.id } });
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
              void runBot(act, page.id, b.id, bot.who, ask.trim(), lang, sheet);
              writeOn(act, page.id, b.id);
            }
            // Escape with words in the field only leaves it, so the ask
            // is not lost; an empty field closes.
            const close =
              e.key === "Escape" ? !ask : e.key === "Backspace" && !ask;
            if (e.key === "Escape" || close) {
              e.preventDefault();
              if (close)
                act.setBlocks(
                  page.id,
                  page.blocks.filter((x) => x.id !== b.id),
                );
              focusAbove(page, b.id, app.focusTitle);
            }
          }}
          placeholder={t("askBot", { bot: name(bot.who) })}
          aria-label={t("askBot", { bot: name(bot.who) })}
          className="h-8 flex-1 bg-transparent text-base outline-none placeholder:text-muted-foreground"
        />
      </div>
    );
  const since = (state.versions[page.id] ?? [])
    .filter(
      (v) =>
        v.task === "start" &&
        v.by === bot.who &&
        (doneAt === undefined || v.at <= doneAt),
    )
    .at(-1);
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
          ? `${t("botWorking", { bot: name(bot.who) })} · ${progress.at}/${progress.of}${t("lineUnit")}`
          : t("botWorking", { bot: name(bot.who) })
        : `${t("botDone", { bot: name(bot.who) })} · ${t("botLines", { n: bot.lines ?? 0 })} · “${bot.ask}”`}
      {bot.state === "done" && since && (
        <button
          type="button"
          onClick={() => act.revertAuthor(page.id, bot.who, since)}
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

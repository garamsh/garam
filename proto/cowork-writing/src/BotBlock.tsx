import { cn } from "@garam/design/lib/utils";
import { useState } from "react";

import { escapeHtml } from "./caret";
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
import { type Actions, useStore } from "./store";

const sleep = (ms: number) => new Promise((done) => setTimeout(done, ms));

// What a bot writes for an ask. The prototype has no model behind it:
// the lines are drawn from the ask and the page, so the way a bot
// writes into a page can be tried without a server.
function draft(
  ask: string,
  page: Page,
  lang: Lang,
): { type: Block["type"]; text: string }[] {
  const ko = lang === "ko";
  const a = ask.toLowerCase();
  const title = page.title || (ko ? "이 페이지" : "this page");
  const has = (...w: string[]) => w.some((x) => a.includes(x));
  const written = page.blocks
    .map((b) => plain(b.text).trim())
    .filter((x) => x && x.length > 4)
    .slice(0, 3);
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
  return [
    {
      type: "p",
      text: ko
        ? `“${ask}”에 대해 ${title}에 초안을 적었습니다.`
        : `A first draft on “${ask}” for ${title}.`,
    },
    {
      type: "bullet",
      text: ko ? "무엇을 하려는지 한 줄로" : "What it is for, in a line",
    },
    {
      type: "bullet",
      text: ko ? "지금까지 정해진 것" : "What is settled so far",
    },
    { type: "bullet", text: ko ? "아직 열린 질문" : "What is still open" },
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
  // The lines arrive one at a time, 120ms apart, each with the bot's
  // colour at its edge for a moment (WritingMark). Where the person
  // asks for less motion they arrive together.
  const still = matchMedia("(prefers-reduced-motion: reduce)").matches;
  let after = blockId;
  const lines = draft(ask, page, lang);
  const made: string[] = [];
  for (const line of lines) {
    const one = {
      ...block(line.type, escapeHtml(line.text), who),
      writing: who,
    };
    act.insertBlock(pageId, after, one, false);
    after = one.id;
    made.push(one.id);
    if (!still) await sleep(120);
  }
  await sleep(still ? 0 : 1200);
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
  act.patchBlock(pageId, blockId, { bot: { who, ask, state: "done" } }, who);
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

// Where a bot is asked: one field under the bot's face. The bot is the
// first one until its name is clicked.
export function BotBlock({ b }: { b: Block }) {
  const { t, lang } = useT();
  const { state, act } = useStore();
  const name = useName();
  const [ask, setAsk] = useState("");
  const bot = b.bot!;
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
            if (e.key === "Escape" || (e.key === "Backspace" && !ask))
              act.setBlocks(
                page.id,
                page.blocks.filter((x) => x.id !== b.id),
              );
          }}
          placeholder={t("askBot", { bot: name(bot.who) })}
          aria-label={t("askBot", { bot: name(bot.who) })}
          className="h-8 flex-1 bg-transparent text-base outline-none placeholder:text-muted-foreground"
        />
      </div>
    );
  return (
    <p
      className={cn(
        "my-0.5 flex items-center gap-1.5 text-xs text-muted-foreground",
        bot.state === "working" && "animate-pulse",
      )}
    >
      <Face id={bot.who} size={16} />
      {bot.state === "working"
        ? t("botWorking", { bot: name(bot.who) })
        : `${t("botDone", { bot: name(bot.who) })} · “${bot.ask}”`}
    </p>
  );
}

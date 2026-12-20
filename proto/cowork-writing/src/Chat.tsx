import { cn } from "@garam/design/lib/utils";
import { ArrowUpRightIcon, XIcon } from "lucide-react";
import { type KeyboardEvent, useEffect, useRef, useState } from "react";

import { useApp } from "./app-context";
import { ago, useT } from "./i18n";
import { BOTS } from "./model";
import { Face, useName } from "./People";
import { useStore } from "./store";

// The bot a line calls by name, in either language, with or without @.
function calledBot(text: string): string | null {
  const low = text.toLowerCase();
  for (const bot of BOTS)
    if (low.includes(bot.name.ko) || low.includes(bot.name.en.toLowerCase()))
      return bot.id;
  return null;
}

// One page's conversation: what people and bots said about it. Calling
// a bot by name hands it the line as work on this page.
export function Thread({
  pageId,
  close,
  showPage,
}: {
  pageId: string;
  close?: () => void;
  showPage?: boolean;
}) {
  const { t } = useT();
  const { state, act } = useStore();
  const app = useApp();
  const name = useName();
  const [text, setText] = useState("");
  const end = useRef<HTMLDivElement>(null);
  const page = state.pages[pageId];
  const lines = state.chats[pageId] ?? [];

  useEffect(
    () => end.current?.scrollIntoView({ block: "end" }),
    [lines.length],
  );

  if (!page) return null;

  const send = () => {
    const said = text.trim();
    if (!said) return;
    act.say(pageId, app.viewer, said);
    setText("");
    const bot = calledBot(said);
    if (bot) app.askBot(pageId, bot, said);
  };
  const keys = (e: KeyboardEvent<HTMLTextAreaElement>) => {
    if (e.nativeEvent.isComposing || e.keyCode === 229) return;
    if (e.key === "Enter" && !e.shiftKey) {
      e.preventDefault();
      send();
    }
  };

  return (
    <div className="flex h-full min-h-0 flex-col">
      <div className="flex h-12 shrink-0 items-center gap-2 px-4">
        <span className="min-w-0 flex-1 truncate text-sm font-medium">
          {showPage ? page.title || t("untitled") : t("chat.aboutPage")}
        </span>
        {showPage && (
          <button
            type="button"
            onClick={() => app.go(pageId)}
            className="flex items-center gap-1 rounded-md px-2 py-1 text-sm text-muted-foreground hover:bg-muted hover:text-foreground"
          >
            {t("chat.openPage")}
            <ArrowUpRightIcon className="size-3.5" />
          </button>
        )}
        {close && (
          <button
            type="button"
            aria-label={t("chat.close")}
            onClick={close}
            className="flex size-8 items-center justify-center rounded-md text-muted-foreground hover:bg-muted touch:size-11"
          >
            <XIcon className="size-4" />
          </button>
        )}
      </div>
      <div className="min-h-0 flex-1 overflow-y-auto px-4">
        {lines.length === 0 && (
          <p className="pt-6 text-sm text-muted-foreground">
            {t("chat.empty")}
          </p>
        )}
        <ul className="flex flex-col gap-3 py-2">
          {lines.map((m) => (
            <li key={m.id} className="flex gap-2.5">
              <Face id={m.who} size={24} />
              <div className="min-w-0">
                <p className="text-xs text-muted-foreground">
                  <span className="font-medium text-foreground/90">
                    {name(m.who)}
                  </span>
                  {" · "}
                  {ago(t, m.at)}
                </p>
                <p className="text-page break-words whitespace-pre-wrap">
                  {m.text}
                </p>
              </div>
            </li>
          ))}
        </ul>
        <div ref={end} />
      </div>
      <div className="shrink-0 p-3">
        <textarea
          value={text}
          rows={2}
          onChange={(e) => setText(e.target.value)}
          onKeyDown={keys}
          placeholder={t("chat.placeholder", { bot: name(BOTS[0].id) })}
          aria-label={t("chat.aboutPage")}
          className="w-full resize-none rounded-lg border bg-transparent px-3 py-2 text-page placeholder:text-muted-foreground focus-visible:ring-2 focus-visible:ring-ring/40 focus-visible:outline-none"
        />
      </div>
    </div>
  );
}

// Chat, as far as Cowork reaches into it: every page someone talked
// about, newest first, with its conversation beside the list.
export function ChatScreen() {
  const { t } = useT();
  const { state } = useStore();
  const name = useName();
  const talked = Object.entries(state.chats)
    .filter(
      ([id, lines]) =>
        lines.length && state.pages[id] && !state.pages[id].trashed,
    )
    .sort((a, b) => (b[1].at(-1)?.at ?? 0) - (a[1].at(-1)?.at ?? 0));
  const [open, setOpen] = useState<string | null>(talked[0]?.[0] ?? null);

  return (
    <div className="flex h-full max-md:flex-col">
      <div className="flex w-72 shrink-0 flex-col border-r max-md:max-h-60 max-md:w-full max-md:border-r-0 max-md:border-b">
        <h1 className="screen-title px-4 pt-6 pb-4 max-md:pt-14">
          {t("menu.chat")}
        </h1>
        {talked.length === 0 && (
          <p className="px-4 text-sm text-muted-foreground">{t("chat.none")}</p>
        )}
        <ul className="min-h-0 flex-1 overflow-y-auto px-2">
          {talked.map(([id, lines]) => {
            const last = lines.at(-1)!;
            return (
              <li key={id}>
                <button
                  type="button"
                  onClick={() => setOpen(id)}
                  className={cn(
                    "flex w-full flex-col items-start gap-0.5 rounded-md px-2 py-2 text-left hover:bg-muted",
                    open === id && "bg-muted",
                  )}
                >
                  <span className="w-full truncate text-sm font-medium">
                    {state.pages[id].title || t("untitled")}
                  </span>
                  <span className="w-full truncate text-xs text-muted-foreground">
                    {name(last.who)}: {last.text}
                  </span>
                </button>
              </li>
            );
          })}
        </ul>
      </div>
      <div className="min-h-0 min-w-0 flex-1">
        {open && <Thread pageId={open} showPage />}
      </div>
    </div>
  );
}

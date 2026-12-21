import { cn } from "@garam/design/lib/utils";
import {
  DropdownMenu,
  DropdownMenuCheckboxItem,
  DropdownMenuContent,
  DropdownMenuLabel,
  DropdownMenuTrigger,
} from "@garam/design/ui/dropdown-menu";
import {
  ArrowUpRightIcon,
  FileTextIcon,
  HashIcon,
  PlusIcon,
  XIcon,
} from "lucide-react";
import { type KeyboardEvent, useEffect, useRef, useState } from "react";

import { useApp } from "./app-context";
import { ago, useT } from "./i18n";
import { BOTS, ME, PEOPLE } from "./model";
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

// What is typed and not yet sent, kept for each conversation, so a
// visit to another screen does not empty the field.
const DRAFT = "cowork-proto-draft:";
function useDraft(id: string): [string, (text: string) => void] {
  const [text, set] = useState(() => localStorage.getItem(DRAFT + id) ?? "");
  const [at, setAt] = useState(id);
  if (at !== id) {
    setAt(id);
    set(localStorage.getItem(DRAFT + id) ?? "");
  }
  return [
    text,
    (next) => {
      set(next);
      try {
        if (next) localStorage.setItem(DRAFT + id, next);
        else localStorage.removeItem(DRAFT + id);
      } catch {
        // A full store keeps the words on the screen only.
      }
    },
  ];
}

// One conversation: a page's, about it, or a room's made in Chat.
// Calling a bot by name in a page's hands it the line as work on the
// page.
export function Thread({
  pageId,
  close,
  showPage,
}: {
  // A page's ID, or a room's.
  pageId: string;
  close?: () => void;
  showPage?: boolean;
}) {
  const { t } = useT();
  const { state, act } = useStore();
  const app = useApp();
  const name = useName();
  const [text, setText] = useDraft(pageId);
  const end = useRef<HTMLDivElement>(null);
  const field = useRef<HTMLTextAreaElement>(null);
  const page = state.pages[pageId];
  const room = state.rooms[pageId];
  const lines = state.chats[pageId] ?? [];

  // The block body returns nothing: Chromium's scrollIntoView returns
  // a Promise, which React would otherwise call as the cleanup.
  useEffect(() => {
    end.current?.scrollIntoView({ block: "end" });
  }, [lines.length]);

  if (!page && !room) return null;

  const send = () => {
    const said = text.trim();
    if (!said) return;
    act.say(pageId, app.viewer, said);
    setText("");
    const bot = page && calledBot(said);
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
        {room ? (
          <RoomHead id={room.id} />
        ) : (
          <span className="min-w-0 flex-1 truncate text-sm font-medium">
            {showPage ? page.title || t("untitled") : t("chat.aboutPage")}
          </span>
        )}
        {showPage && page && (
          <button
            type="button"
            onClick={() => app.go(pageId)}
            className="flex min-h-7 items-center gap-1 rounded-md px-2 py-1 text-sm text-muted-foreground hover:bg-muted hover:text-foreground touch:min-h-11"
          >
            {t("chat.openPage")}
            <ArrowUpRightIcon className="size-3.5" />
          </button>
        )}
        {close && (
          <button
            type="button"
            aria-label={t("close")}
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
            {room ? t("chat.emptyRoom") : t("chat.empty")}
          </p>
        )}
        <ul className="flex max-w-[42rem] flex-col gap-3 py-2">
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
          ref={field}
          autoFocus={!!close}
          value={text}
          rows={2}
          onChange={(e) => setText(e.target.value)}
          onKeyDown={keys}
          placeholder={
            room
              ? t("chat.roomPlaceholder")
              : t("chat.placeholder", { bot: name(BOTS[0].id) })
          }
          aria-label={room ? room.title : t("chat.aboutPage")}
          className="w-full max-w-[42rem] resize-none rounded-lg border border-foreground/50 bg-transparent px-3 py-2 text-page placeholder:text-muted-foreground focus-visible:ring-2 focus-visible:ring-ring/40 focus-visible:outline-none"
        />
      </div>
    </div>
  );
}

// A room's name, changed in place, and who is in it, changed from the
// same list a page's Share picks from.
function RoomHead({ id }: { id: string }) {
  const { t } = useT();
  const { state, act } = useStore();
  const name = useName();
  const room = state.rooms[id];
  return (
    <div className="flex min-w-0 flex-1 items-center gap-2">
      <input
        value={room.title}
        onChange={(e) => act.setRoom(id, { title: e.target.value })}
        aria-label={t("chat.roomName")}
        className="h-8 min-w-0 flex-1 truncate rounded-md bg-transparent px-1 text-sm font-medium outline-none hover:bg-muted/60 focus-visible:ring-2 focus-visible:ring-ring/40"
      />
      <DropdownMenu>
        <DropdownMenuTrigger
          aria-label={t("chat.members")}
          className="flex h-8 items-center gap-1 rounded-md px-1.5 hover:bg-muted touch:h-11"
        >
          <span className="flex -space-x-1">
            {room.members.slice(0, 4).map((m) => (
              <Face key={m} id={m} size={20} />
            ))}
          </span>
          <span className="text-xs text-muted-foreground">
            {room.members.length}
          </span>
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end" className="min-w-44">
          <DropdownMenuLabel>{t("chat.members")}</DropdownMenuLabel>
          {PEOPLE.map((p) => (
            <DropdownMenuCheckboxItem
              key={p.id}
              checked={room.members.includes(p.id)}
              disabled={p.id === ME}
              onSelect={(e) => e.preventDefault()}
              onCheckedChange={(on) =>
                act.setRoom(id, {
                  members: on
                    ? [...room.members, p.id]
                    : room.members.filter((m) => m !== p.id),
                })
              }
            >
              <Face id={p.id} />
              {name(p.id)}
            </DropdownMenuCheckboxItem>
          ))}
        </DropdownMenuContent>
      </DropdownMenu>
    </div>
  );
}

// Chat, as far as Cowork reaches into it: the rooms made here and every
// page someone talked about, newest first, with the conversation beside
// the list.
export function ChatScreen() {
  const { t } = useT();
  const { state, act } = useStore();
  const name = useName();
  const last = (id: string) => state.chats[id]?.at(-1);
  const talked = [
    ...Object.values(state.rooms).map((r) => ({
      id: r.id,
      title: r.title,
      room: true,
      at: last(r.id)?.at ?? r.at,
    })),
    ...Object.keys(state.chats)
      .filter(
        (id) =>
          state.chats[id].length && state.pages[id] && !state.pages[id].trashed,
      )
      .map((id) => ({
        id,
        title: state.pages[id].title || t("untitled"),
        room: false,
        at: last(id)!.at,
      })),
  ].sort((a, b) => b.at - a.at);
  const [open, setOpen] = useState<string | null>(talked[0]?.id ?? null);
  const make = () => setOpen(act.makeRoom(t("chat.newRoomName")));

  return (
    <div className="flex h-full max-md:flex-col">
      <div className="flex w-72 shrink-0 flex-col border-r max-md:max-h-60 max-md:w-full max-md:border-r-0 max-md:border-b">
        <div className="flex items-center gap-2 px-4 pt-24 pb-4 max-md:pt-14">
          <h1 className="screen-title flex-1">{t("menu.chat")}</h1>
          <button
            type="button"
            onClick={make}
            className="flex h-8 items-center gap-1 rounded-md px-2 text-sm text-muted-foreground hover:bg-muted hover:text-foreground touch:h-11"
          >
            <PlusIcon className="size-4" />
            {t("chat.newRoom")}
          </button>
        </div>
        {talked.length === 0 && (
          <p className="px-4 text-sm text-muted-foreground">{t("chat.none")}</p>
        )}
        <ul className="min-h-0 flex-1 overflow-y-auto px-2">
          {talked.map((x) => {
            const said = last(x.id);
            return (
              <li key={x.id}>
                <button
                  type="button"
                  onClick={() => setOpen(x.id)}
                  className={cn(
                    "flex min-h-11 w-full flex-col items-start gap-0.5 rounded-md px-2 py-2 text-left hover:bg-muted",
                    open === x.id && "bg-muted",
                  )}
                >
                  <span className="flex w-full items-center gap-1.5 text-sm font-medium">
                    {x.room ? (
                      <HashIcon className="size-3.5 shrink-0 text-muted-foreground" />
                    ) : (
                      <FileTextIcon className="size-3.5 shrink-0 text-muted-foreground" />
                    )}
                    <span className="truncate">{x.title}</span>
                  </span>
                  <span className="w-full truncate text-xs text-muted-foreground">
                    {said
                      ? `${name(said.who)}: ${said.text}`
                      : t("chat.noLines")}
                  </span>
                </button>
              </li>
            );
          })}
        </ul>
      </div>
      <div className="min-h-0 min-w-0 flex-1">
        {open && <Thread key={open} pageId={open} showPage />}
      </div>
    </div>
  );
}

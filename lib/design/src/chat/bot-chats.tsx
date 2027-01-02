import { ChevronDownIcon, ChevronRightIcon, PlusIcon } from "lucide-react";
import { type ReactNode, useState } from "react";

import { cn } from "../lib/class-names";
import { StageGlyph } from "../inbox/stage-glyph";
import { StatusMark } from "../components/status-mark";
import { DeleteChatDialog, ManagedChatRow, RenameChatDialog } from "./manage";

/** One of the chats a bot has, where it has more than one (ADR-0505). */
export interface BotChat {
  id: string;
  name: string;
  // The person's own name for it, and the name it has without one.
  named?: string;
  own: string;
  // The bot is at work in it, or waits for the person's answer.
  state?: "working" | "yours";
  // When a message was last said, which orders the chats.
  at: string;
  // The same, as the app writes a time.
  when: ReactNode;
  archived?: boolean;
  deletable?: boolean;
}

export interface BotChatsWords {
  // The line of a folded bot, and the row that lists every chat.
  count: (count: number) => string;
  all: (count: number) => string;
  newChat: (bot: string) => string;
  // What a press on the fold does; waiting where a chat waits for the
  // person while folded.
  fold: (bot: string, open: boolean, waiting: boolean) => string;
  list: (bot: string) => string;
  working: string;
  yours: string;
}

/** What is done to one of a bot's chats. */
export interface BotChatsPort {
  // Answers what to say where it failed.
  rename: (chat: BotChat, name: string) => Promise<string | void>;
  archive: (chat: BotChat, archived: boolean) => Promise<string | void>;
  remove: (chat: BotChat) => Promise<string | void>;
  // The line the delete question asks under its title.
  removeLine: (chat: BotChat) => string;
}

export interface BotChatsProps<C> {
  // The chat on screen, which may be one of a bot's.
  open?: string;
  // The element a chat's row is, a button or a link to it.
  row: (
    bot: C,
    chat: BotChat,
    props: { className: string; current: boolean; children: ReactNode },
  ) => ReactNode;
  port: BotChatsPort;
  words: BotChatsWords;
  // Absent where the app begins no further chat, and then not offered.
  newChat?: (bot: C) => void;
  // Lists every chat of the bot in the middle of the window.
  all: (bot: C) => void;
}

// How many of a bot's chats the menu lists.
export const CHATS_LISTED = 4;

export const liveChats = (chats: readonly BotChat[] = []) =>
  chats.filter((chat) => !chat.archived);

/**
 * The chats the menu lists, the latest first. Where there are more than
 * it holds, those waiting for the person come first, then the one on
 * screen, then those at work, then the latest.
 */
export function listedChats(chats: readonly BotChat[], open?: string) {
  const recent = liveChats(chats).sort(
    (a, b) => Date.parse(b.at) - Date.parse(a.at),
  );
  const rank = (chat: BotChat) => {
    if (chat.state === "yours") return 0;
    if (chat.id === open) return 1;
    return chat.state === "working" ? 2 : 3;
  };
  // The sort keeps the order of the latest within a rank.
  const kept = new Set(
    [...recent].sort((a, b) => rank(a) - rank(b)).slice(0, CHATS_LISTED),
  );
  return recent.filter((chat) => kept.has(chat));
}

/** The folded bot's mark of a waiting chat, and what opens its chats. */
export function BotFold({
  bot,
  chats,
  open,
  toggle,
  newChat,
  words,
}: {
  bot: string;
  chats: readonly BotChat[];
  open: boolean;
  toggle: () => void;
  newChat?: () => void;
  words: BotChatsWords;
}) {
  const waiting = !open && liveChats(chats).some((c) => c.state === "yours");
  const label = words.fold(bot, open, waiting);
  const Icon = open ? ChevronDownIcon : ChevronRightIcon;
  const press =
    "flex h-6 min-w-6 items-center justify-center gap-1 rounded-action text-muted-foreground outline-none hover:text-foreground focus-visible:ring-3 focus-visible:ring-ring/50 max-md:h-11 max-md:min-w-11";
  return (
    <div
      className={cn(
        "absolute right-1.5 z-10 flex gap-px",
        open ? "top-0.5" : "bottom-1",
      )}
    >
      {open && newChat && (
        <button
          type="button"
          aria-label={words.newChat(bot)}
          title={words.newChat(bot)}
          onClick={newChat}
          className={press}
        >
          <PlusIcon aria-hidden className="size-4" />
        </button>
      )}
      <button
        type="button"
        aria-expanded={open}
        aria-label={label}
        title={label}
        onClick={toggle}
        className={press}
      >
        {waiting && <StageGlyph stage="yours" />}
        <Icon aria-hidden className="size-3.5" />
      </button>
    </div>
  );
}

/** How a chat stands, held with no mark too so names start in line. */
export function BotChatMark({
  state,
  words,
}: {
  state: BotChat["state"];
  words: { working: string; yours: string };
}) {
  return (
    <span className="flex size-4 shrink-0 items-center justify-center">
      {state === "working" && (
        <StatusMark kind="bot" status="working" label={words.working} />
      )}
      {state === "yours" && (
        <>
          <StageGlyph stage="yours" />
          <span className="sr-only">{words.yours}</span>
        </>
      )}
    </span>
  );
}

const ROW =
  "flex h-8 w-full min-w-0 items-center gap-2 rounded-row pr-2.5 pl-13 text-left text-sm text-sidebar-foreground outline-none hover:bg-sidebar-accent hover:[--status-surface:var(--sidebar-accent)] [--status-surface:var(--sidebar)] focus-visible:ring-3 focus-visible:ring-ring/50 aria-[current]:bg-sidebar-accent aria-[current]:font-semibold aria-[current]:text-foreground aria-[current]:[--status-surface:var(--sidebar-accent)] max-md:h-11";

/** The chats of an unfolded bot, each with its own menu. */
export function BotChats<C extends { name: string }>({
  bot,
  chats,
  words,
  menu,
  open,
  row,
  port,
  all,
}: Omit<BotChatsProps<C>, "newChat" | "words"> & {
  bot: C;
  chats: readonly BotChat[];
  words: BotChatsWords;
  menu: {
    more: (name: string) => string;
    rename: string;
    archive: string;
    unarchive: string;
    select: string;
    remove: string;
    cancel: string;
    name: string;
    save: string;
    deleteTitle: (name: string) => string;
    deletedTitle: string;
    deleting: string;
    ok: string;
  };
}) {
  const [naming, setNaming] = useState<BotChat>();
  const [removing, setRemoving] = useState<BotChat>();
  const [failure, setFailure] = useState<string>();
  const total = liveChats(chats).length;
  return (
    <>
      {failure && (
        <p role="alert" className="px-2 py-1 text-xs text-danger">
          {failure}
        </p>
      )}
      <ul aria-label={words.list(bot.name)} className="flex flex-col">
        {listedChats(chats, open).map((chat) => (
          <ManagedChatRow
            key={chat.id}
            name={chat.name}
            words={menu}
            narrow
            rename={() => setNaming(chat)}
            archive={() => {
              setFailure(undefined);
              void port
                .archive(chat, true)
                .then((failed) => setFailure(failed || undefined));
            }}
            remove={
              chat.deletable === false ? undefined : () => setRemoving(chat)
            }
          >
            {row(bot, chat, {
              className: ROW,
              current: chat.id === open,
              children: (
                <>
                  <BotChatMark state={chat.state} words={words} />
                  <span className="min-w-0 flex-1 truncate">{chat.name}</span>
                  {/* The time gives its place to the row's menu. */}
                  <span className="shrink-0 text-caption font-normal text-muted-foreground group-hover/chat:invisible group-has-[[aria-haspopup]:focus-visible]/chat:invisible group-has-[[data-state=open]]/chat:invisible touch:visible!">
                    {chat.when}
                  </span>
                </>
              ),
            })}
          </ManagedChatRow>
        ))}
      </ul>
      {total > CHATS_LISTED && (
        <button
          type="button"
          onClick={() => all(bot)}
          className={cn(ROW, "text-muted-foreground")}
        >
          <span aria-hidden className="size-4 shrink-0" />
          <span className="truncate">{words.all(total)}</span>
        </button>
      )}
      {naming && (
        <RenameChatDialog
          words={{
            title: menu.rename,
            field: menu.name,
            save: menu.save,
            cancel: menu.cancel,
          }}
          name={naming.named ?? ""}
          placeholder={naming.own}
          maxLength={80}
          save={(name) => port.rename(naming, name)}
          close={() => setNaming(undefined)}
        />
      )}
      {removing && (
        <DeleteChatDialog
          words={{
            title: menu.deleteTitle(removing.name),
            deleted: menu.deletedTitle,
            line: port.removeLine(removing),
            action: menu.remove,
            working: menu.deleting,
            cancel: menu.cancel,
            done: menu.ok,
          }}
          confirm={async () => {
            const failed = await port.remove(removing);
            return failed ? { failure: failed } : undefined;
          }}
          close={() => setRemoving(undefined)}
        />
      )}
    </>
  );
}

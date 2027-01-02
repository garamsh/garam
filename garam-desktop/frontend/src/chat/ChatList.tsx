import { SendIcon } from "lucide-react";
import {
  ChatList as SharedChatList,
  type ListedChat,
} from "@garam/design/chat/list";
import type { BotChat, BotChatsPort } from "@garam/design/chat/bot-chats";
import { particles } from "@garam/design/cowork/errand/josa";
import {
  type BotStatus,
  StatusFace,
} from "@garam/design/components/status-mark";
import { type Kept, useKeptNote } from "./KeptNotices";

import { useRef } from "react";

import type { ChatManage } from "./chatManage";
import { ChatWhose, type Whose } from "./ChatWhose";
import { NotIsolated } from "../bots/NotIsolated";
import { useFavorites } from "../components/favorites";
import { useStars } from "../components/stars";
import type { HubWork, Participant } from "../core/hub";
import { HubAvatar } from "../components/HubAvatar";
import { InColumn } from "../menu/ListColumn";
import { useFormat, useT } from "../i18n";
import { sentWhen } from "../lib/sentWhen";
import { FarPlace, FarStatusFace } from "../far/FarFace";
import { atDate, type FarBot, LOST } from "../far/useFars";
import { useDrawWork, useSay, listable } from "./works";

// What a row says of a chat besides its name: when it was last said,
// how the bot stands, and whose it is, the person's own where no
// organization is named.
export interface ChatRow extends Whose {
  at?: string;
  status?: BotStatus;
  // Why it is marked as not there, where that is known.
  statusLabel?: string;
  // The bot's own name, and the one the person gave the chat.
  own?: string;
  named?: string;
  // The bot is deleted, and its chat is read only.
  gone?: boolean;
}

// The chats of the bots that have more than one (ADR-0505), by bot, and
// what is done to them. A bot with one chat stays a row of its own.
export interface SeveralChats {
  chats: ReadonlyMap<string, readonly BotChat[]>;
  // The chat on screen.
  open?: string;
  port: BotChatsPort;
  choose: (bot: Participant, chat: string) => void;
  // Absent while further chats are not begun here.
  newChat?: (bot: Participant) => void;
  // Lists every chat of the bot.
  all: (bot: Participant) => void;
}

// The chats the owner has, one for each bot it runs: the starred first,
// then the others the latest first. A row is the face with its status,
// the name, when it was last said and whose it is, with a dot where
// something is unread. Its menu names, archives and deletes the chat,
// and the archived ones are listed in their place while asked for.
export function ChatList({
  chats,
  archived,
  everyone,
  manage,
  unread,
  rows,
  open,
  asks = 0,
  choose,
  reading,
  works = [],
  openWork,
  far = [],
  chooseFar,
  lost = 0,
  chooseLost,
  unisolated,
  several,
}: {
  // Absent, each bot has the one chat.
  several?: SeveralChats;
  // The bots of this PC that run without isolation.
  unisolated?: ReadonlySet<string>;
  // Those with a chat, in the order shown.
  chats: Participant[];
  // The archived chats, in the order shown.
  archived: Participant[];
  manage: ChatManage;
  // Everyone the owner can chat with, a starred one with no chat yet
  // among them.
  everyone: Participant[];
  // How many messages of each chat are unread, by id.
  unread: ReadonlyMap<string, number>;
  // What each row says, by id.
  rows: ReadonlyMap<string, ChatRow>;
  open?: string;
  // How many times a chat was asked for by name, from outside the list
  // too.
  asks?: number;
  choose: (one: Participant) => void;
  // Whether the chats are still being read.
  reading: boolean;
  // What the bots of this PC work on.
  works?: readonly HubWork[];
  // Opens a chat with its panel at one of its bot's works.
  openWork?: (one: Participant, id: string) => void;
  // The bots of the owner's other PCs, and opening the chat with one.
  far?: readonly FarBot[];
  chooseFar?: (one: FarBot) => void;
  // How many texts for those PCs were not delivered and have no chat left,
  // and opening them.
  lost?: number;
  chooseLost?: () => void;
}) {
  const t = useT();
  const format = useFormat();
  const say = useSay();
  const draw = useDrawWork();
  const starring = useStars();
  const [stars] = useFavorites("chat", [
    ...everyone,
    ...far.map((of) => ({ id: of.id, name: of.bot.Name })),
  ]);
  const favorites = stars.filter(
    (one) => !archived.some((other) => other.id === one.id),
  );
  // What stayed of the chats that went, kept while the rest are tried
  // again.
  const kept = useRef<Kept>({});
  const keptNote = useKeptNote();
  const drawn = works.filter(listable).map((work) => ({
    ...draw(work),
    bot: work.bot,
  }));

  const listedAs = (
    one: Participant,
    of: { archived?: boolean; favorite?: boolean },
  ): ListedChat & { one: Participant } => {
    const row = rows.get(one.id) ?? {};
    const starred = starring.starred("chat", one.id);
    const kept = several?.chats.get(one.id);
    return {
      ...of,
      // What deleting the row deletes: an archived one is left alone
      // while another is not.
      holds:
        kept && (kept.filter((chat) => !chat.archived).length || kept.length),
      one,
      id: one.id,
      name: one.name,
      mark: unisolated?.has(one.id) && <NotIsolated />,
      face: (
        <StatusFace
          kind="bot"
          status={row.status}
          size={28}
          label={
            row.statusLabel ??
            (row.status ? t(`team.status.${row.status}`) : "")
          }
        >
          <HubAvatar id={one.id} size={28} />
        </StatusFace>
      ),
      when: row.at && sentWhen(row.at, new Date(), format),
      unread: unread.get(one.id) ?? 0,
      org: row.org,
      off: row.status === "offline",
      // A bot that left no name is already called deleted.
      under: (doing) =>
        row.gone && one.name !== t("chat.gone") ? (
          t("chat.gone")
        ) : (
          <ChatWhose whose={row} doing={doing} />
        ),
      star: {
        on: starred,
        label: t(starred ? "star.unstar" : "star.star"),
        toggle: () =>
          starring.toggle({ kind: "chat", id: one.id, name: one.name }),
      },
      named: row.named,
      own: row.own ?? one.name,
      works: drawn.filter((work) => work.bot === one.id),
      chats: several?.chats.get(one.id),
    };
  };
  const farAs = (
    of: FarBot,
    favorite: boolean,
  ): ListedChat & { far: FarBot } => {
    const starred = starring.starred("chat", of.id);
    return {
      far: of,
      favorite,
      fixed: true,
      deletable: false,
      id: of.id,
      name: of.bot.Name,
      own: of.bot.Name,
      face: <FarStatusFace of={of} size={28} />,
      when:
        of.bot.LastAt > 0 &&
        sentWhen(atDate(of.bot.LastAt).toISOString(), new Date(), format),
      unread: of.bot.Unread,
      off: !of.pc.On,
      under: (doing) => <FarPlace of={of} doing={doing || of.bot.Doing} />,
      star: {
        on: starred,
        label: t(starred ? "star.unstar" : "star.star"),
        toggle: () =>
          starring.toggle({ kind: "chat", id: of.id, name: of.bot.Name }),
      },
    };
  };
  // A starred one shows with no message yet, as a bot of this PC does.
  const isStarred = (id: string) => stars.some((one) => one.id === id);
  const farShown = far.filter(
    (of) => !of.bot.Archived && (of.bot.LastAt > 0 || isStarred(of.id)),
  );
  // The unstarred of this PC and the organizations in the order given,
  // each of the other PCs' before the first said earlier than it.
  const latest = chats
    .filter((one) => !isStarred(one.id))
    .map((one) => ({
      at: Date.parse(rows.get(one.id)?.at ?? "") || 0,
      chat: listedAs(one, {}) as ListedChat,
    }));
  for (const of of farShown
    .filter((one) => !isStarred(one.id))
    .sort((a, b) => b.bot.LastAt - a.bot.LastAt)) {
    const before = latest.findIndex((other) => other.at < of.bot.LastAt);
    latest.splice(before < 0 ? latest.length : before, 0, {
      at: of.bot.LastAt,
      chat: farAs(of, false),
    });
  }
  const listed: ListedChat[] = [
    ...favorites.flatMap<ListedChat>((one) =>
      farShown.some((of) => of.id === one.id)
        ? farShown.filter((of) => of.id === one.id).map((of) => farAs(of, true))
        : everyone.some((other) => other.id === one.id)
          ? [listedAs(one as Participant, { favorite: true })]
          : [],
    ),
    ...latest.map((one) => one.chat),
    ...(lost > 0
      ? [
          {
            id: LOST,
            name: t("far.lost"),
            own: t("far.lost"),
            face: (
              <span className="grid size-7 place-items-center rounded-full border">
                <SendIcon aria-hidden className="size-3.5" />
              </span>
            ),
            unread: 0,
            fixed: true,
            deletable: false,
            under: () => <span>{t("far.lostCount", { count: lost })}</span>,
          },
        ]
      : []),
    ...archived.map((one) => listedAs(one, { archived: true })),
  ];
  // What is done to chats is done to this PC's and the organizations'.
  const own = (chat: ListedChat) =>
    (chat as ListedChat & { one: Participant }).one;

  // With nothing to list, the shared list draws nothing and the fold
  // under the menu stays closed.
  return (
    <InColumn>
      <SharedChatList
        chats={listed}
        hideEmpty
        reading={reading}
        open={open}
        openOrg={open ? rows.get(open)?.org?.id : undefined}
        asks={asks}
        row={(chat, { className, current, children }) => (
          <button
            type="button"
            aria-current={current || undefined}
            onClick={() =>
              chat.id === LOST
                ? chooseLost?.()
                : "far" in chat
                  ? chooseFar?.(chat.far as FarBot)
                  : choose(own(chat))
            }
            className={className}
          >
            {children}
          </button>
        )}
        botChats={
          several && {
            open: several.open,
            port: several.port,
            newChat: several.newChat && ((chat) => several.newChat!(own(chat))),
            all: (chat) => several.all(own(chat)),
            row: (bot, chat, { className, current, children }) => (
              <button
                type="button"
                aria-current={current || undefined}
                onClick={() => several.choose(own(bot), chat.id)}
                className={className}
              >
                {children}
              </button>
            ),
            words: {
              count: (count) => t("chat.several.count", { count }),
              all: (count) => t("chat.several.all", { count }),
              newChat: (name) =>
                t("chat.several.new", { name, wa: particles(name).wa }),
              fold: (name, open, waiting) =>
                t(
                  open
                    ? "chat.several.fold"
                    : waiting
                      ? "chat.several.unfoldWaiting"
                      : "chat.several.unfold",
                  { name },
                ),
              list: (name) => t("chat.several.list", { name }),
              working: t("team.status.working"),
              yours: t("chat.several.yours"),
            },
          }
        }
        works={{
          say,
          time: (at) => format.time(at, { hour: "numeric", minute: "2-digit" }),
          open: openWork && ((chat, id) => openWork(own(chat), id)),
          label: (name, count, open) =>
            t(open ? "bots.worksFold" : "bots.works", { name, count }),
        }}
        onDeleteClosed={() => {
          kept.current = {};
        }}
        port={{
          rename: (chat, name) => manage.rename(own(chat), name),
          archive: (these, archive) => manage.archive(these.map(own), archive),
          removeLine: () => t("chat.deleteLine"),
          remove: async (these) => {
            const came = await manage.remove(these.map(own));
            kept.current = {
              keptBy: came.keptBy || kept.current.keptBy,
              missing: came.missing || kept.current.missing,
              retries: came.retries || kept.current.retries,
              botRemoved: came.botRemoved || kept.current.botRemoved,
            };
            const note = keptNote(kept.current);
            const left = these.filter((chat) =>
              came.left.some((one) => one.id === chat.id),
            );
            if (came.left.length === 0) return { left, note };
            return {
              left,
              failure:
                came.left.length > 1
                  ? t("chat.deleteSomeFailed", { count: came.left.length })
                  : t("chat.deleteFailed", { reason: came.failure ?? "" }),
              note,
            };
          },
        }}
        words={{
          list: t("chat.list"),
          chats: t("chat.chats"),
          archived: t("chat.archived"),
          favorites: t("star.favorites"),
          starred: t("star.starred"),
          unread: (count) => t("chat.unread", { count }),
          reading: t("shell.reading"),
          more: (name) => t("chat.manage", { name }),
          rename: t("chat.rename"),
          archive: t("chat.archive"),
          unarchive: t("chat.unarchive"),
          select: t("chat.select"),
          remove: t("chat.delete"),
          picked: (count) => t("chat.picked", { count }),
          cancel: t("chat.cancel"),
          name: t("chat.name"),
          save: t("chat.save"),
          deleteTitle: (name) => t("chat.deleteTitle", { name }),
          deleteTitleMany: (count) => t("chat.deleteTitleMany", { count }),
          deletedTitle: t("chat.deletedTitle"),
          deletedTitleMany: (count) => t("chat.deletedTitleMany", { count }),
          deleting: t("chat.deleting"),
          ok: t("chat.ok"),
          orgFilter: t("inbox.orgFilter"),
          orgAll: t("inbox.orgAll"),
          orgAllShort: t("inbox.orgAllShort"),
        }}
      />
    </InColumn>
  );
}

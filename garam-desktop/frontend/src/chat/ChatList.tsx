import {
  ChatList as SharedChatList,
  type ListedChat,
} from "@garam/design/chat/list";
import {
  type BotStatus,
  StatusFace,
} from "@garam/design/components/status-mark";
import { type Kept, useKeptNote } from "./KeptNotices";

import { useRef } from "react";

import type { ChatManage } from "./chatManage";
import { ChatWhose, type Whose } from "./ChatWhose";
import { useFavorites } from "../components/favorites";
import { useStars } from "../components/stars";
import type { HubWork, Participant } from "../core/hub";
import { HubAvatar } from "../components/HubAvatar";
import { InColumn } from "../menu/ListColumn";
import { useFormat, useT } from "../i18n";
import { sentWhen } from "../lib/sentWhen";
import { drawnWork, useSay, listable } from "./works";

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
}: {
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
}) {
  const t = useT();
  const format = useFormat();
  const say = useSay();
  const starring = useStars();
  const [stars] = useFavorites("chat", everyone);
  const favorites = stars.filter(
    (one) => !archived.some((other) => other.id === one.id),
  );
  // What stayed of the chats that went, kept while the rest are tried
  // again.
  const kept = useRef<Kept>({});
  const keptNote = useKeptNote();
  const drawn = works.filter(listable).map((work) => ({
    ...drawnWork(work),
    bot: work.bot,
  }));

  const listedAs = (
    one: Participant,
    of: { archived?: boolean; favorite?: boolean },
  ): ListedChat & { one: Participant } => {
    const row = rows.get(one.id) ?? {};
    const starred = starring.starred("chat", one.id);
    return {
      ...of,
      one,
      id: one.id,
      name: one.name,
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
    };
  };
  const listed = [
    ...favorites.map((one) => listedAs(one, { favorite: true })),
    ...chats
      .filter((one) => !favorites.some((other) => other.id === one.id))
      .map((one) => listedAs(one, {})),
    ...archived.map((one) => listedAs(one, { archived: true })),
  ];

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
            onClick={() => choose(chat.one)}
            className={className}
          >
            {children}
          </button>
        )}
        works={{
          say,
          time: (at) => format.time(at, { hour: "2-digit", minute: "2-digit" }),
          open: openWork && ((chat, id) => openWork(chat.one, id)),
          label: (name, count, open) =>
            t(open ? "bots.worksFold" : "bots.works", { name, count }),
        }}
        onDeleteClosed={() => {
          kept.current = {};
        }}
        port={{
          rename: (chat, name) => manage.rename(chat.one, name),
          archive: (these, archive) =>
            manage.archive(
              these.map((chat) => chat.one),
              archive,
            ),
          removeLine: () => t("chat.deleteLine"),
          remove: async (these) => {
            const came = await manage.remove(these.map((chat) => chat.one));
            kept.current = {
              keptBy: came.keptBy || kept.current.keptBy,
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

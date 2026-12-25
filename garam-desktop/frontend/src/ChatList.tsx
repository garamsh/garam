import {
  ArchiveFilter,
  ChatSelectionBar,
  DeleteChatDialog,
  ManagedChatRow,
  RenameChatDialog,
} from "@garam/design/chat/manage";
import {
  type BotStatus,
  StatusFace,
} from "@garam/design/components/status-mark";
import { type Kept, useKeptNote } from "./KeptNotices";
import { UnreadDot } from "@garam/design/components/unread-dot";

import { useRef, useState } from "react";

import { CHAT_NAME, type ChatManage } from "./chatManage";
import { ChatWhose, type Whose } from "./ChatWhose";
import { StarMark, useFavorites } from "./favorites";
import { useStars } from "./stars";
import type { Participant } from "./hub";
import { HubAvatar } from "./HubAvatar";
import { InColumn } from "./ListColumn";
import { useFormat, useT } from "./i18n";
import { RowsLoading } from "./Loading";
import { OrgFilter } from "./OrgFilter";
import { sentWhen } from "./sentWhen";

// What a row says of a chat besides its name: when it was last said,
// how the bot stands, and whose it is, the person's own where no
// organization is named.
export interface ChatRow extends Whose {
  at?: string;
  status?: BotStatus;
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
}) {
  const t = useT();
  const format = useFormat();
  const starring = useStars();
  const [stars] = useFavorites("chat", everyone);
  const favorites = stars.filter(
    (one) => !archived.some((other) => other.id === one.id),
  );
  const [inArchive, setInArchive] = useState(false);
  // The chats picked, while picking.
  const [picked, setPicked] = useState<ReadonlySet<string>>();
  const [naming, setNaming] = useState<Participant>();
  const [removing, setRemoving] = useState<Participant[]>();
  // What stayed of the chats that went, kept while the rest are tried
  // again.
  const kept = useRef<Kept>({});
  const keptNote = useKeptNote();
  const [failure, setFailure] = useState<string>();
  // With nothing archived there is no archive to be in.
  const archive = inArchive && archived.length > 0;
  const [chosen, setChosen] = useState<string>();
  // A chat that opens, or is asked for, outside the chosen organization
  // brings every organization back, so its row is listed.
  const [seen, setSeen] = useState({ open, asks });
  if (seen.open !== open || seen.asks !== asks) {
    setSeen({ open, asks });
    if (chosen && open && rows.get(open)?.org?.id !== chosen)
      setChosen(undefined);
  }
  // With nothing to list, the fold under the menu stays closed.
  if (
    !reading &&
    chats.length === 0 &&
    favorites.length === 0 &&
    archived.length === 0 &&
    !removing
  )
    return null;
  const listed = archive
    ? archived
    : [
        ...favorites,
        ...chats.filter(
          (one) => !favorites.some((favorite) => favorite.id === one.id),
        ),
      ];
  // The organizations the listed chats are of, with what is unread in
  // each.
  const orgs = new Map<string, { id: string; name: string; yours: number }>();
  let total = 0;
  let own = false;
  for (const one of listed) {
    const count = unread.get(one.id) ?? 0;
    total += count;
    const org = rows.get(one.id)?.org;
    if (!org) own = true;
    else
      orgs.set(org.id, {
        ...org,
        yours: (orgs.get(org.id)?.yours ?? 0) + count,
      });
  }
  // Offered only where a choice would leave some chats out; one whose
  // organization is no longer listed counts as none chosen.
  const filtered = orgs.size > (own ? 0 : 1);
  const only = filtered && chosen && orgs.has(chosen) ? chosen : undefined;
  const ofChosen = (one: Participant) =>
    !only || rows.get(one.id)?.org?.id === only;
  const hidden = listed.reduce(
    (sum, one) =>
      sum + (ofChosen(one) || one.id === open ? 0 : (unread.get(one.id) ?? 0)),
    0,
  );
  const starred = archive ? [] : favorites.filter(ofChosen);
  const others = listed.slice(archive ? 0 : favorites.length).filter(ofChosen);
  const marked = [...starred, ...others].filter((one) => picked?.has(one.id));
  const stopPicking = () => setPicked(undefined);
  const flip = (id: string) =>
    setPicked((was) => {
      const next = new Set(was);
      if (!next.delete(id)) next.add(id);
      return next;
    });
  const archiveThese = (ones: Participant[]) => {
    setFailure(undefined);
    void manage.archive(ones, !archive).then(setFailure);
    stopPicking();
  };
  const list = (label: string, shown: Participant[], star = false) => (
    <ul aria-label={label} className="flex flex-col">
      {shown.map((one) => {
        const count = one.id === open ? 0 : (unread.get(one.id) ?? 0);
        const row = rows.get(one.id) ?? {};
        return (
          <ManagedChatRow
            key={one.id}
            name={one.name}
            words={{
              more: (name) => t("chat.manage", { name }),
              rename: t("chat.rename"),
              archive: t("chat.archive"),
              unarchive: t("chat.unarchive"),
              select: t("chat.select"),
              remove: t("chat.delete"),
            }}
            archived={archive}
            star={{
              on: starring.starred("chat", one.id),
              label: t(
                starring.starred("chat", one.id) ? "star.unstar" : "star.star",
              ),
              toggle: () =>
                starring.toggle({ kind: "chat", id: one.id, name: one.name }),
            }}
            selection={
              picked && {
                picked: picked.has(one.id),
                toggle: () => flip(one.id),
              }
            }
            rename={() => setNaming(one)}
            archive={() => archiveThese([one])}
            remove={() => setRemoving([one])}
            select={() => flip(one.id)}
          >
            <button
              type="button"
              aria-current={one.id === open || undefined}
              onClick={() => choose(one)}
              className="flex h-12.5 w-full items-center gap-2.5 rounded-md pr-2.5 pl-5.5 text-left text-sm transition-colors [--status-surface:var(--sidebar)] hover:bg-sidebar-accent hover:[--status-surface:var(--sidebar-accent)] aria-[current]:[--status-surface:var(--sidebar-accent)] aria-[current]:bg-sidebar-accent aria-[current]:font-medium"
            >
              <StatusFace
                kind="bot"
                status={row.status}
                size={28}
                label={row.status ? t(`team.status.${row.status}`) : ""}
              >
                <HubAvatar id={one.id} size={28} />
              </StatusFace>
              <span className="flex min-w-0 flex-1 flex-col">
                <span className="flex items-center gap-2">
                  <span className="min-w-0 flex-1 truncate">{one.name}</span>
                  {star && <StarMark />}
                  {count > 0 && (
                    <UnreadDot label={t("chat.unread", { count })} />
                  )}
                  {/* The time gives its place to the row's menu. */}
                  {row.at && (
                    <span className="shrink-0 text-caption font-normal text-muted-foreground group-hover/chat:invisible group-has-[[aria-haspopup]:focus-visible]/chat:invisible group-has-[[data-state=open]]/chat:invisible touch:visible!">
                      {sentWhen(row.at, new Date(), format)}
                    </span>
                  )}
                </span>
                <span className="flex items-center gap-1 text-caption font-normal text-muted-foreground">
                  {/* A bot that left no name is already called deleted. */}
                  {row.gone && one.name !== t("chat.gone") ? (
                    t("chat.gone")
                  ) : (
                    <ChatWhose whose={row} />
                  )}
                </span>
              </span>
            </button>
          </ManagedChatRow>
        );
      })}
    </ul>
  );
  return (
    <InColumn>
      <nav aria-label={t("chat.list")} className="flex flex-col">
        {filtered && (
          <div className="flex px-2 pb-1">
            <OrgFilter
              menu
              orgs={[...orgs.values()].sort((x, y) =>
                x.name.localeCompare(y.name),
              )}
              total={total}
              only={only}
              choose={setChosen}
              unseen={
                hidden > 0 ? t("chat.unread", { count: hidden }) : undefined
              }
            />
          </div>
        )}
        {picked && (
          <ChatSelectionBar
            count={marked.length}
            words={{
              count: (count) => t("chat.picked", { count }),
              archive: t("chat.archive"),
              unarchive: t("chat.unarchive"),
              remove: t("chat.delete"),
              cancel: t("chat.cancel"),
            }}
            archived={archive}
            archive={() => archiveThese(marked)}
            remove={() => setRemoving(marked)}
            cancel={stopPicking}
          />
        )}
        {failure && (
          <p role="alert" className="px-2 py-1 text-xs text-danger">
            {failure}
          </p>
        )}
        {reading && <RowsLoading />}
        {starred.length > 0 && (
          <>
            <p className="px-2 py-1 text-caption text-muted-foreground">
              {t("star.favorites")}
            </p>
            {list(t("star.favorites"), starred, true)}
            {others.length > 0 && (
              <div aria-hidden className="mx-2 my-1 border-t" />
            )}
          </>
        )}
        {list(archive ? t("chat.archived") : t("chat.chats"), others)}
        {archived.length > 0 && (
          <div className="flex px-2 py-1">
            <ArchiveFilter
              label={t("chat.archived")}
              on={archive}
              toggle={() => {
                setInArchive(!archive);
                stopPicking();
              }}
            />
          </div>
        )}
      </nav>
      {naming && (
        <RenameChatDialog
          words={{
            title: t("chat.rename"),
            field: t("chat.name"),
            save: t("chat.save"),
            cancel: t("chat.cancel"),
          }}
          name={rows.get(naming.id)?.named ?? ""}
          placeholder={rows.get(naming.id)?.own ?? naming.name}
          maxLength={CHAT_NAME}
          save={(name) => manage.rename(naming, name)}
          close={() => setNaming(undefined)}
        />
      )}
      {removing && (
        <DeleteChatDialog
          words={{
            title:
              removing.length === 1
                ? t("chat.deleteTitle", { name: removing[0].name })
                : t("chat.deleteTitleMany", { count: removing.length }),
            line: t("chat.deleteLine"),
            action: t("chat.delete"),
            working: t("chat.deleting"),
            cancel: t("chat.cancel"),
            done: t("chat.ok"),
          }}
          confirm={async () => {
            const came = await manage.remove(removing);
            stopPicking();
            kept.current = {
              keptBy: came.keptBy || kept.current.keptBy,
              botRemoved: came.botRemoved || kept.current.botRemoved,
            };
            const note = keptNote(kept.current);
            // Confirming again goes on with what did not go.
            if (came.left.length > 0) {
              setRemoving(came.left);
              return {
                failure:
                  came.left.length > 1
                    ? t("chat.deleteSomeFailed", { count: came.left.length })
                    : t("chat.deleteFailed", { reason: came.failure ?? "" }),
                note,
              };
            }
            return note ? { note } : undefined;
          }}
          close={() => {
            kept.current = {};
            setRemoving(undefined);
          }}
        />
      )}
    </InColumn>
  );
}

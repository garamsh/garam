import {
  ArchiveFilter,
  ChatSelectionBar,
  DeleteChatDialog,
  ManagedChatRow,
  RenameChatDialog,
} from "@garam/design/chat/manage";
import { listedWorks, rowCount, useNow } from "@garam/design/chat/work";
import { WorkCount, WorkRows } from "@garam/design/chat/work-rows";
import {
  type BotStatus,
  StatusFace,
} from "@garam/design/components/status-mark";
import { type Kept, useKeptNote } from "./KeptNotices";
import { UnreadDot } from "@garam/design/components/unread-dot";

import { Fragment, useRef, useState } from "react";

import { CHAT_NAME, type ChatManage } from "./chatManage";
import { ChatWhose, type Whose } from "./ChatWhose";
import { StarMark, useFavorites } from "./favorites";
import { useStars } from "./stars";
import type { HubWork, Participant } from "./hub";
import { HubAvatar } from "./HubAvatar";
import { InColumn } from "./ListColumn";
import { useFormat, useT } from "./i18n";
import { RowsLoading } from "./Loading";
import { OrgFilter } from "./OrgFilter";
import { sentWhen } from "./sentWhen";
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
  const drawn = works.filter(listable).map((work) => ({
    ...drawnWork(work),
    bot: work.bot,
  }));
  const now = useNow(false, drawn.length > 0);
  // The chats whose works are open as rows under them.
  const [unfolded, setUnfolded] = useState<ReadonlySet<string>>(new Set());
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
  for (const one of listed) {
    const count = unread.get(one.id) ?? 0;
    total += count;
    const org = rows.get(one.id)?.org;
    if (org)
      orgs.set(org.id, {
        ...org,
        yours: (orgs.get(org.id)?.yours ?? 0) + count,
      });
  }
  // Offered only where the chats are of two organizations or more; one
  // whose organization is no longer listed counts as none chosen.
  const filtered = orgs.size > 1;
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
        const listedOf = listedWorks(
          drawn.filter((work) => work.bot === one.id),
          now,
        );
        const beside = picked ? 0 : rowCount(listedOf);
        const spread = beside > 0 && unfolded.has(one.id);
        // A bot that is off keeps its task, and does nothing with it.
        const inHand =
          row.status !== "offline" &&
          listedOf.find((work) => work.state === "running");
        return (
          <Fragment key={one.id}>
            <ManagedChatRow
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
                  starring.starred("chat", one.id)
                    ? "star.unstar"
                    : "star.star",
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
              <div className="relative">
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
                    label={
                      row.statusLabel ??
                      (row.status ? t(`team.status.${row.status}`) : "")
                    }
                  >
                    <HubAvatar id={one.id} size={28} />
                  </StatusFace>
                  <span className="flex min-w-0 flex-1 flex-col">
                    <span className="flex items-center gap-2">
                      <span className="min-w-0 flex-1 truncate">
                        {one.name}
                      </span>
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
                    <span
                      className={`flex items-center gap-1 text-caption font-normal text-muted-foreground ${beside > 0 ? "pr-8 max-md:pr-12" : ""}`}
                    >
                      {/* A bot that left no name is already called deleted. */}
                      {row.gone && one.name !== t("chat.gone") ? (
                        t("chat.gone")
                      ) : (
                        <ChatWhose
                          whose={row}
                          // With its rows open, they say what it does.
                          doing={
                            inHand && !spread
                              ? (inHand.name ?? t("work.working"))
                              : undefined
                          }
                        />
                      )}
                    </span>
                  </span>
                </button>
                <WorkCount
                  count={beside}
                  open={spread}
                  toggle={() =>
                    setUnfolded((was) => {
                      const next = new Set(was);
                      if (!next.delete(one.id)) next.add(one.id);
                      return next;
                    })
                  }
                  label={t(spread ? "bots.worksFold" : "bots.works", {
                    name: one.name,
                    count: beside,
                  })}
                  // Above the row's menu button, which is laid over this
                  // corner and takes the press even while unseen.
                  className="absolute right-2.5 bottom-1 z-10"
                />
              </div>
            </ManagedChatRow>
            {spread && (
              <li className="pr-2 pb-1 pl-11">
                <WorkRows
                  works={listedOf}
                  say={say}
                  time={(at) =>
                    format.time(at, { hour: "2-digit", minute: "2-digit" })
                  }
                  open={openWork && ((id) => openWork(one, id))}
                />
              </li>
            )}
          </Fragment>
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

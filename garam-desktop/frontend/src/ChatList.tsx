import {
  type BotStatus,
  StatusFace,
} from "@garam/design/components/status-mark";
import { UnreadDot } from "@garam/design/components/unread-dot";

import { useState } from "react";

import { ChatWhose, type Whose } from "./ChatWhose";
import { StarMark, useFavorites } from "./favorites";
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
}

// The chats the owner has, one for each bot it runs: the starred first,
// then the others the latest first. A row is the face with its status,
// the name, when it was last said and whose it is, with a dot where
// something is unread.
export function ChatList({
  chats,
  everyone,
  unread,
  rows,
  open,
  asks = 0,
  choose,
  reading,
}: {
  // Those with a chat, in the order shown.
  chats: Participant[];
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
  const [favorites] = useFavorites("chat", everyone);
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
  if (!reading && chats.length === 0 && favorites.length === 0) return null;
  const listed = [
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
  const starred = favorites.filter(ofChosen);
  const others = listed.slice(favorites.length).filter(ofChosen);
  const list = (label: string, shown: Participant[], star = false) => (
    <ul aria-label={label} className="flex flex-col">
      {shown.map((one) => {
        const count = one.id === open ? 0 : (unread.get(one.id) ?? 0);
        const row = rows.get(one.id) ?? {};
        return (
          <li key={one.id}>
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
                  {row.at && (
                    <span className="shrink-0 text-caption font-normal text-muted-foreground">
                      {sentWhen(row.at, new Date(), format)}
                    </span>
                  )}
                </span>
                <span className="flex items-center gap-1 text-caption font-normal text-muted-foreground">
                  <ChatWhose whose={row} />
                </span>
              </span>
            </button>
          </li>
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
        {list(t("chat.chats"), others)}
      </nav>
    </InColumn>
  );
}

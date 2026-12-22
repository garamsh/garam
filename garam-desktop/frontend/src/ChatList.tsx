import {
  type BotStatus,
  StatusFace,
} from "@garam/design/components/status-mark";
import { UnreadDot } from "@garam/design/components/unread-dot";

import { StarMark, useFavorites } from "./favorites";
import type { Participant } from "./hub";
import { HubAvatar } from "./HubAvatar";
import { InColumn } from "./ListColumn";
import { useFormat, useT } from "./i18n";
import { RowsLoading } from "./Loading";
import { Mark } from "./OrgFilter";
import { sentWhen } from "./sentWhen";

// What a row says of a chat besides its name: when it was last said,
// how the bot stands, and whose it is, the person's own where no
// organization is named.
export interface ChatRow {
  at?: string;
  status?: BotStatus;
  org?: { id: string; name: string };
  teams?: string[];
  moreTeams?: number;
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
  choose: (one: Participant) => void;
  // Whether the chats are still being read.
  reading: boolean;
}) {
  const t = useT();
  const format = useFormat();
  const [favorites] = useFavorites("chat", everyone);
  const others = chats.filter(
    (one) => !favorites.some((favorite) => favorite.id === one.id),
  );
  // With nothing to list, the fold under the menu stays closed.
  if (!reading && chats.length === 0 && favorites.length === 0) return null;
  const whose = ({ org, teams = [], moreTeams = 0 }: ChatRow) => {
    if (!org) return t("chat.myBot");
    const [first, ...others] = teams;
    const more = others.length + moreTeams;
    return [
      org.name,
      first,
      more > 0 && t("chat.moreTeams", { count: String(more) }),
    ]
      .filter(Boolean)
      .join(" ");
  };
  const list = (label: string, shown: Participant[], starred = false) => (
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
              className="flex h-12 w-full items-center gap-2 rounded-md px-2 text-left text-sm transition-colors [--status-surface:var(--sidebar)] hover:bg-sidebar-accent hover:[--status-surface:var(--sidebar-accent)] aria-[current]:[--status-surface:var(--sidebar-accent)] aria-[current]:bg-sidebar-accent aria-[current]:font-medium"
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
                  {starred && <StarMark />}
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
                  {row.org ? (
                    <Mark org={row.org} />
                  ) : (
                    <span
                      aria-hidden
                      className="flex size-3.5 shrink-0 items-center justify-center rounded-sm bg-foreground/14 text-badge font-semibold"
                    >
                      {[...t("shell.you")][0]}
                    </span>
                  )}
                  <span className="truncate">{whose(row)}</span>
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
        {reading && <RowsLoading />}
        {favorites.length > 0 && (
          <>
            <p className="px-2 py-1 text-caption text-muted-foreground">
              {t("star.favorites")}
            </p>
            {list(t("star.favorites"), favorites, true)}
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

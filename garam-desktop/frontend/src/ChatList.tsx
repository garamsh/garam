import { UnreadDot } from "@garam/design/components/unread-dot";

import { StarMark, useFavorites } from "./favorites";
import type { Participant } from "./hub";
import { HubAvatar } from "./HubAvatar";
import { InColumn } from "./ListColumn";
import { useT } from "./i18n";
import { RowsLoading } from "./Loading";

// The chats the owner has, one for each bot it runs: the starred first,
// then the others the latest first. A row is the face and the name,
// with a dot where something is unread.
export function ChatList({
  chats,
  everyone,
  unread,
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
  open?: string;
  choose: (one: Participant) => void;
  // Whether the chats are still being read.
  reading: boolean;
}) {
  const t = useT();
  const [favorites] = useFavorites("chat", everyone);
  const others = chats.filter(
    (one) => !favorites.some((favorite) => favorite.id === one.id),
  );
  // With nothing to list, the fold under the menu stays closed.
  if (!reading && chats.length === 0 && favorites.length === 0) return null;
  const list = (label: string, rows: Participant[], starred = false) => (
    <ul aria-label={label} className="flex flex-col">
      {rows.map((one) => {
        const count = one.id === open ? 0 : (unread.get(one.id) ?? 0);
        return (
          <li key={one.id}>
            <button
              type="button"
              aria-current={one.id === open || undefined}
              onClick={() => choose(one)}
              className="flex h-8 w-full items-center gap-2 rounded-md px-2 text-left text-sm transition-colors hover:bg-sidebar-accent aria-[current]:bg-sidebar-accent aria-[current]:font-medium"
            >
              <HubAvatar id={one.id} size={22} />
              <span className="min-w-0 flex-1 truncate">{one.name}</span>
              {starred && <StarMark />}
              {count > 0 && <UnreadDot label={t("chat.unread", { count })} />}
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

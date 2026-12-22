import { UnreadDot } from "@garam/design/components/unread-dot";

import type { Participant } from "./hub";
import { HubAvatar } from "./HubAvatar";
import { InColumn } from "./ListColumn";
import { useT } from "./i18n";
import { RowsLoading } from "./Loading";

// The chats the owner has, one for each bot it runs, the latest first:
// a row of the face and the name, with a dot where something is unread.
export function ChatList({
  chats,
  unread,
  open,
  choose,
  reading,
}: {
  // Those with a chat, in the order shown.
  chats: Participant[];
  // How many messages of each chat are unread, by id.
  unread: ReadonlyMap<string, number>;
  open?: string;
  choose: (one: Participant) => void;
  // Whether the chats are still being read.
  reading: boolean;
}) {
  const t = useT();
  // With no chat yet, the fold under the menu stays closed.
  if (!reading && chats.length === 0) return null;
  return (
    <InColumn>
      <nav aria-label={t("chat.list")} className="flex flex-col">
        {reading && <RowsLoading />}
        <ul aria-label={t("chat.chats")} className="flex flex-col">
          {chats.map((one) => {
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
                  {count > 0 && (
                    <UnreadDot label={t("chat.unread", { count })} />
                  )}
                </button>
              </li>
            );
          })}
        </ul>
      </nav>
    </InColumn>
  );
}

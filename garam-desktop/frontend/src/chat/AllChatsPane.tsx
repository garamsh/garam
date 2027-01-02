import { AllChats, type WholeChat } from "@garam/design/chat/all-chats";
import type { BotChatsPort } from "@garam/design/chat/bot-chats";
import { CHAT_FACE, chatHead } from "@garam/design/chat/shape";

import { HubAvatar } from "../components/HubAvatar";
import type { Participant } from "../core/hub";
import { useT } from "../i18n";

// Every chat of one bot in the middle of the window.
export function AllChatsPane({
  bot,
  chats,
  open,
  choose,
  port,
  newChat,
}: {
  bot: Participant;
  chats: readonly WholeChat[];
  open?: string;
  choose: (chat: string) => void;
  port: BotChatsPort;
  // Absent where no further chat is begun.
  newChat?: () => void;
}) {
  const t = useT();
  const count = chats.filter((one) => !one.archived).length;
  return (
    <>
      <header className={`${chatHead} gap-3`}>
        <HubAvatar id={bot.id} size={CHAT_FACE} />
        <div className="min-w-0">
          <h2 className="truncate text-sm font-semibold">{bot.name}</h2>
          <p className="text-caption text-muted-foreground">
            {t("chat.several.count", { count })}
          </p>
        </div>
      </header>
      <AllChats
        chats={chats}
        open={open}
        port={port}
        newChat={newChat}
        row={(chat, { className, current, children }) => (
          <button
            type="button"
            aria-current={current || undefined}
            onClick={() => choose(chat.id)}
            className={className}
          >
            {children}
          </button>
        )}
        words={{
          list: t("chat.several.list", { name: bot.name }),
          search: t("chat.several.search"),
          newChat: t("chat.new"),
          archived: t("chat.several.archived"),
          noMatch: t("chat.several.noMatch"),
          noArchived: t("chat.several.noArchived"),
          working: t("team.status.working"),
          yours: t("chat.several.yours"),
          more: (name) => t("chat.manage", { name }),
          rename: t("chat.rename"),
          archive: t("chat.archive"),
          unarchive: t("chat.unarchive"),
          select: t("chat.select"),
          remove: t("chat.delete"),
          cancel: t("chat.cancel"),
          name: t("chat.name"),
          save: t("chat.save"),
          deleteTitle: (name) => t("chat.deleteTitle", { name }),
          deletedTitle: t("chat.deletedTitle"),
          deleting: t("chat.deleting"),
          ok: t("chat.ok"),
        }}
      />
    </>
  );
}

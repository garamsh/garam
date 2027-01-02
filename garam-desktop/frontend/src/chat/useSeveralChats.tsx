import type { BotChatsPort } from "@garam/design/chat/bot-chats";
import type { WholeChat } from "@garam/design/chat/all-chats";
import { useHanded } from "@garam/design/hooks/use-handed";
import { useCallback, useMemo } from "react";

import type { Conversation, HubWork } from "../core/hub";
import { useFormat, useT } from "../i18n";
import { sentWhen } from "../lib/sentWhen";
import { message } from "../lib/message";
import { usePolled } from "../lib/usePolled";
import type { ChatCore } from "./Chat";
import { chatID, openChat } from "./severalChats";
import { useTellKept } from "./KeptNotices";
import { runs } from "./works";

// Each of this PC's bots' chats as the screens draw them, which of them
// is open, and what is done to one (ADR-0505).
export function useSeveralChats({
  core,
  byBot,
  works,
  names,
  changed,
}: {
  core: ChatCore;
  byBot: ReadonlyMap<string, readonly Conversation[]>;
  works: readonly HubWork[] | undefined;
  // What each bot is called, which stands for a chat with no title.
  names: ReadonlyMap<string, string>;
  // Reads the chats again.
  changed: () => void;
}) {
  const t = useT();
  const format = useFormat();
  const tellKept = useTellKept();
  const [chosen, setChosen] =
    useHanded<Readonly<Record<string, string>>>("chat.chosen");
  const cards = usePolled(useCallback(() => core.openCards(), [core]));

  const chats = useMemo(() => {
    // A card or a work that names no chat is in the bot's first.
    const working = new Set(
      (works ?? []).filter(runs).map((one) => one.chat || one.bot),
    );
    const yours = new Set((cards.data ?? []).map((one) => one.chat || one.Bot));
    return new Map<string, WholeChat[]>(
      [...byBot].map(([bot, kept]) => [
        bot,
        kept.map((one) => {
          const id = chatID(one);
          const own = names.get(bot) ?? bot;
          return {
            id,
            name: one.title || own,
            named: one.name || undefined,
            own: one.name ? own : one.title || own,
            state: yours.has(id)
              ? "yours"
              : working.has(id)
                ? "working"
                : undefined,
            at: one.last.sentAt,
            when: sentWhen(one.last.sentAt, new Date(), format),
            line: one.last.body,
            archived: one.archived,
          };
        }),
      ]),
    );
  }, [byBot, works, cards.data, names, format]);

  const chatOf = (bot: string) => openChat(bot, byBot.get(bot), chosen?.[bot]);
  const pick = (bot: string, chat?: string) => {
    const { [bot]: _, ...rest } = chosen ?? {};
    setChosen(chat ? { ...rest, [bot]: chat } : rest);
  };
  // Nothing of a chat just archived or deleted stays chosen.
  const drop = (chat: string) =>
    setChosen(
      Object.fromEntries(
        Object.entries(chosen ?? {}).filter(([, id]) => id !== chat),
      ),
    );
  const done = async (act: () => Promise<unknown>) => {
    try {
      await act();
      return undefined;
    } catch (error) {
      return message(error, t);
    } finally {
      changed();
    }
  };
  const port: BotChatsPort = {
    rename: (chat, name) => done(() => core.setChat(chat.id, { name })),
    archive: (chat, archived) =>
      done(async () => {
        await core.setChat(chat.id, { archived });
        if (archived) drop(chat.id);
      }),
    remove: (chat) =>
      done(async () => {
        const came = await core.deleteChat(chat.id);
        drop(chat.id);
        // Said above the app: the rows this came from may be gone.
        tellKept(t("chat.deletedTitle"), came);
      }),
    removeLine: () => t("chat.deleteLine"),
  };
  return { chats, chatOf, pick, port };
}

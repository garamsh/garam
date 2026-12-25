import { Toast } from "@garam/design/ui/toast";
import { useEffect, useRef, useState } from "react";

import { HubAvatar } from "./HubAvatar";
import { useShownChat } from "./shownChat";
import type { Core } from "./place";
import type { UnreadChats } from "./waiting";

interface News {
  bot: string;
  name: string;
  message: string;
  body: string;
}

// Tells what a bot wrote in a chat that is not on the screen, out of the
// read that counts the unread beside Chat. One toast stands for a bot
// and shows the latest it wrote.
export function MessageToasts({
  read,
  core,
  open,
}: {
  // Absent until the chats are read, and while they cannot be.
  read: UnreadChats | undefined;
  core: Pick<Core, "notifications">;
  open: (bot: string) => void;
}) {
  const [news, setNews] = useState<News[]>([]);
  // The messages already told, or unread before the app looked.
  const told = useRef(new Set<string>());
  // Where a read has answered: what it first holds is not news.
  const looked = useRef(new Set<string>());
  const shown = useShownChat();

  useEffect(() => {
    if (!read) return;
    let current = true;
    const fromBot = read.chats.filter((one) => one.fromBot);
    const fresh = fromBot.filter(
      (one) => looked.current.has(one.source) && !told.current.has(one.message),
    );
    for (const one of fromBot) told.current.add(one.message);
    for (const source of read.sources) looked.current.add(source);
    const unread = new Map(fromBot.map((one) => [one.bot, one]));
    // One goes once it is read, and shows what was written since.
    setNews((all) =>
      all.flatMap((one) => {
        const now = unread.get(one.bot);
        return now ? [now] : [];
      }),
    );
    if (fresh.length) {
      // Where the choice cannot be read, the person is told.
      void core
        .notifications()
        .then(
          (kinds) => kinds.chats,
          () => true,
        )
        .then((wanted) => {
          if (!current || !wanted) return;
          setNews((all) => {
            const newer = new Map(fresh.map((one) => [one.bot, one]));
            const kept = all.map((one) => newer.get(one.bot) ?? one);
            const stood = new Set(all.map((one) => one.bot));
            return [...kept, ...fresh.filter((one) => !stood.has(one.bot))];
          });
        });
    }
    return () => {
      current = false;
    };
  }, [read, core]);

  const drop = (bot: string) =>
    setNews((all) => all.filter((one) => one.bot !== bot));
  if (shown && news.some((one) => one.bot === shown)) drop(shown);
  return news
    .filter((one) => one.bot !== shown)
    .map((one) => (
      <Toast
        key={one.bot}
        icon={<HubAvatar id={one.bot} size={32} />}
        title={one.name}
        text={one.body}
        duration={6_000}
        open={() => {
          drop(one.bot);
          open(one.bot);
        }}
        close={() => drop(one.bot)}
      />
    ));
}

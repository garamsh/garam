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
  // The messages already decided on, or unread before the app looked.
  const told = useRef(new Set<string>());
  // Where a read has answered: what it first holds is not news.
  const looked = useRef(new Set<string>());
  const shown = useShownChat();
  // Whether chats are told of, as last read; absent until it is read.
  const wanted = useRef<boolean>(undefined);

  useEffect(() => {
    if (!read) return;
    let current = true;
    const fromBot = read.chats.filter((one) => one.fromBot);
    const fresh = fromBot.filter(
      (one) => looked.current.has(one.source) && !told.current.has(one.message),
    );
    // A fresh one is marked only once the choice says what to do with
    // it, so that a read in between does not lose it.
    for (const one of fromBot) {
      if (!fresh.includes(one)) told.current.add(one.message);
    }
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
      void core
        .notifications()
        .then(
          (kinds) => kinds.chats,
          () => wanted.current,
        )
        .then((chats) => {
          if (!current || chats === undefined) return;
          wanted.current = chats;
          for (const one of fresh) told.current.add(one.message);
          if (!chats) return;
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
        mark={one.message}
        duration={6_000}
        open={() => {
          drop(one.bot);
          open(one.bot);
        }}
        close={() => drop(one.bot)}
      />
    ));
}

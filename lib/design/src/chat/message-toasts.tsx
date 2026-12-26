"use client";

import { useEffect, useRef, useState, type ReactNode } from "react";

import { Toast } from "../ui/toast";

export interface BotMessage {
  // What the chat is with: one toast stands for it.
  bot: string;
  name: string;
  // The last message's id and words.
  message: string;
  body: string;
  // Whether the other one wrote the last message.
  fromBot: boolean;
  // Where it was read, one of the read's sources.
  source: string;
}

export interface UnreadMessages {
  chats: BotMessage[];
  // Where this read answered whole.
  sources: string[];
}

// Tells what a bot wrote in a chat that is not on the screen, out of a
// read of the unread ones. One toast stands for a bot and shows the
// latest it wrote. It is drawn inside a `Toaster`.
export function MessageToasts({
  read,
  wanted,
  shown,
  face,
  open,
}: {
  // Absent until the chats are read, and while they cannot be.
  read: UnreadMessages | undefined;
  // Asks whether the person wants to be told of chats. Its identity is
  // held while the person is the same.
  wanted: () => Promise<boolean>;
  // Whom the chat on the screen is with.
  shown: string | undefined;
  face: (bot: BotMessage) => ReactNode;
  open: (bot: BotMessage) => void;
}) {
  const [news, setNews] = useState<BotMessage[]>([]);
  // The messages already decided on, or unread before the first look.
  const told = useRef(new Set<string>());
  // Where a read has answered: what it first holds is not news.
  const looked = useRef(new Set<string>());
  // The choice as last read; absent until it is read.
  const choice = useRef<boolean>(undefined);
  const [drawn, setDrawn] = useState(read);

  // One goes once it is read, and shows what was written since.
  if (read && read !== drawn) {
    setDrawn(read);
    const unread = new Map(
      read.chats.filter((one) => one.fromBot).map((one) => [one.bot, one]),
    );
    setNews((all) =>
      all.flatMap((one) => {
        const now = unread.get(one.bot);
        return now ? [now] : [];
      }),
    );
  }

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
    if (fresh.length) {
      void wanted()
        .catch(() => choice.current)
        .then((chats) => {
          if (!current || chats === undefined) return;
          choice.current = chats;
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
  }, [read, wanted]);

  const drop = (bot: string) =>
    setNews((all) => all.filter((one) => one.bot !== bot));
  if (shown && news.some((one) => one.bot === shown)) drop(shown);
  return news
    .filter((one) => one.bot !== shown)
    .map((one) => (
      <Toast
        key={one.bot}
        icon={face(one)}
        title={one.name}
        text={one.body}
        mark={one.message}
        duration={6_000}
        open={() => {
          drop(one.bot);
          open(one);
        }}
        close={() => drop(one.bot)}
      />
    ));
}

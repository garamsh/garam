"use client";

import { useEffect, useRef, useState, type ReactNode } from "react";

import { Toast } from "../ui/toast";

export interface BotMessage {
  // What the chat is with.
  bot: string;
  // Which of its chats, where it may have several. One toast stands for
  // a chat.
  chat?: string;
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
// read of the unread ones. One toast stands for a chat and shows the
// latest written in it. It is drawn inside a `Toaster`.
const chatOf = (one: BotMessage) => one.chat ?? one.bot;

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
  // The chat on the screen: its chat, or else its bot.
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
      read.chats.filter((one) => one.fromBot).map((one) => [chatOf(one), one]),
    );
    setNews((all) =>
      all.flatMap((one) => {
        const now = unread.get(chatOf(one));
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
            const newer = new Map(fresh.map((one) => [chatOf(one), one]));
            const kept = all.map((one) => newer.get(chatOf(one)) ?? one);
            const stood = new Set(all.map(chatOf));
            return [...kept, ...fresh.filter((one) => !stood.has(chatOf(one)))];
          });
        });
    }
    return () => {
      current = false;
    };
  }, [read, wanted]);

  const drop = (chat: string) =>
    setNews((all) => all.filter((one) => chatOf(one) !== chat));
  if (shown && news.some((one) => chatOf(one) === shown)) drop(shown);
  return news
    .filter((one) => chatOf(one) !== shown)
    .map((one) => (
      <Toast
        key={chatOf(one)}
        icon={face(one)}
        title={one.name}
        text={one.body}
        mark={one.message}
        duration={6_000}
        open={() => {
          drop(chatOf(one));
          open(one);
        }}
        close={() => drop(chatOf(one))}
      />
    ));
}

import type { Conversation } from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/message";
import type { Bot as PlaceBot } from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/place";
import { atWork } from "../bots/state";
import type { HubWork } from "../core/hub";
import { runs } from "./works";

// The owner's chats by bot. A bot's first chat has the bot's ID, and
// what a further one is called by is in chat.
export const chatID = (one: Conversation) => one.chat || one.with;

// A chat of bot's that has no message yet, which the hub keeps nothing of.
export const newChatID = (bot: string) => `new:${bot}`;

export function chatsByBot(all: readonly Conversation[]) {
  const bots = new Map<string, Conversation[]>();
  for (const one of all) {
    const had = bots.get(one.with);
    if (had) had.push(one);
    else bots.set(one.with, [one]);
  }
  return bots;
}

// What a bot's one row says of all its chats: the latest words of those
// not archived, what is unread in them, and the name of the first. The
// bot is archived where every chat of it is.
export function rowOf(chats: readonly Conversation[]) {
  const live = chats.filter((one) => !one.archived);
  const shown = live.length ? live : chats;
  const latest = shown.reduce((a, b) =>
    Date.parse(b.last.sentAt) > Date.parse(a.last.sentAt) ? b : a,
  );
  return {
    last: latest.last,
    unread: live.reduce((sum, one) => sum + one.unread, 0),
    // The row of a bot with one chat left is that chat's.
    name:
      (live.length === 1
        ? live[0]
        : chats.find((one) => chatID(one) === one.with)
      )?.name ?? "",
    archived: live.length === 0,
  };
}

// The chat of a bot that opens: the one chosen while it is kept, else
// the first, else the latest of what is left. An archived one opens by
// itself only where every chat is.
export function openChat(
  bot: string,
  chats: readonly Conversation[] = [],
  chosen?: string,
) {
  if (chosen && chats.some((one) => chatID(one) === chosen)) return chosen;
  const live = chats.filter((one) => !one.archived);
  const left = live.length ? live : chats;
  if (left.length === 0 || left.some((one) => chatID(one) === bot)) return bot;
  const { last } = rowOf(left);
  return chatID(left.find((one) => one.last === last)!);
}

export type ChatAct = "rename" | "archive" | "unarchive" | "delete";

// The chats that what is done to a bot's own row is done to. The row has
// a menu only with one chat left, and what is archived is left alone by
// its delete.
export function rowChats(
  bot: string,
  chats: readonly Conversation[] = [],
  act: ChatAct,
) {
  if (chats.length === 0) return [bot];
  const live = chats.filter((one) => !one.archived);
  const of = {
    rename: (live.length ? live : chats).slice(0, 1),
    archive: live,
    unarchive: chats.filter((one) => one.archived),
    delete: live.length ? live : chats,
  }[act];
  return of.map(chatID);
}

// Whether the bot is at work in the chat. A bot's first chat is run by
// the bot, which the place says it of; of several, the works say which,
// once they are read. A further chat is run by a Bot of its own, and the
// place says it of that one. Where it lists none, the works say it, of a
// bot that is not down.
export function atWorkIn({
  bot,
  chat,
  chats,
  works,
  here,
  side,
}: {
  bot: string;
  chat: string;
  // How many chats the bot has.
  chats: number;
  works: readonly HubWork[] | undefined;
  // The bot, and the Bot that holds the chat, as the place lists them.
  here: PlaceBot | undefined;
  side: PlaceBot | undefined;
}) {
  const inChat = () =>
    !!works?.some((one) => runs(one) && (one.chat || one.bot) === chat);
  if (chat !== bot) {
    if (side) return atWork(side);
    return !here?.stopped && !here?.fault && inChat();
  }
  return !!here && atWork(here) && (chats < 2 || !works || inChat());
}

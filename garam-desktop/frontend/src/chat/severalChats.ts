import type { Conversation } from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/message";

// The owner's chats by bot. A bot's first chat has the bot's ID, and
// what a further one is called by is in chat.
export const chatID = (one: Conversation) => one.chat || one.with;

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
    name: chats.find((one) => chatID(one) === one.with)?.name ?? "",
    archived: live.length === 0,
  };
}

// The chat of a bot that opens: the one chosen while it is kept, else
// the first, else the latest of what is left.
export function openChat(
  bot: string,
  chats: readonly Conversation[] = [],
  chosen?: string,
) {
  const kept = (id?: string) => chats.some((one) => chatID(one) === id);
  if (chosen && kept(chosen)) return chosen;
  if (chats.length === 0 || kept(bot)) return bot;
  const { last } = rowOf(chats);
  return chatID(chats.find((one) => one.last === last)!);
}

import { Toast } from "@garam/design/ui/toast";
import { useEffect, useRef, useState } from "react";

import { HubAvatar } from "./HubAvatar";
import { type HubCore, OWNER } from "./hub";

const READ_MS = 3_000;
const STAYS_MS = 6_000;

interface News {
  bot: string;
  name: string;
  message: string;
  body: string;
}

// Tells what a bot wrote in a chat the person is not reading. A message
// is news once it has stayed unread from one read to the next: the chat
// on the screen reads its own in between.
export function MessageToasts({
  core,
  open,
}: {
  core: Pick<HubCore, "conversations" | "participants">;
  open: (bot: string) => void;
}) {
  const [news, setNews] = useState<News[]>([]);
  // The unread messages the last read found, and those already told or
  // there before the app looked.
  const waiting = useRef(new Set<string>());
  const told = useRef<Set<string>>(undefined);

  useEffect(() => {
    let current = true;
    let next: ReturnType<typeof setTimeout>;
    const read = async () => {
      const chats = await core.conversations(OWNER);
      const unread = chats.filter(
        (one) =>
          one.unread > 0 && !one.archived && one.last.sender === one.with,
      );
      const first = !told.current;
      told.current ??= new Set(unread.map((one) => one.last.id));
      const fresh = unread.filter(
        (one) => !first && !told.current!.has(one.last.id),
      );
      const stayed = fresh.filter((one) => waiting.current.has(one.last.id));
      const people = stayed.length ? await core.participants() : [];
      if (!current) return;
      waiting.current = new Set(fresh.map((one) => one.last.id));
      const told_ = told.current;
      const add = stayed.flatMap((one) => {
        const bot = people.find((p) => p.id === one.with && p.kind === "bot");
        told_.add(one.last.id);
        return bot
          ? [
              {
                bot: bot.id,
                name: bot.name,
                message: one.last.id,
                body: one.last.body,
              },
            ]
          : [];
      });
      // One goes once it is read, and gives way to a newer one.
      const still = new Set(unread.map((one) => one.last.id));
      setNews((all) => [
        ...all.filter(
          (one) =>
            still.has(one.message) && !add.some((a) => a.bot === one.bot),
        ),
        ...add,
      ]);
    };
    const again = () => {
      read()
        .catch(() => undefined)
        .finally(() => {
          if (current) next = setTimeout(again, READ_MS);
        });
    };
    again();
    return () => {
      current = false;
      clearTimeout(next);
    };
  }, [core]);

  const drop = (message: string) =>
    setNews((all) => all.filter((one) => one.message !== message));
  return news.map((one) => (
    <Toast
      key={one.message}
      icon={<HubAvatar id={one.bot} size={32} />}
      title={one.name}
      text={one.body}
      duration={STAYS_MS}
      open={() => {
        drop(one.message);
        open(one.bot);
      }}
      close={() => drop(one.message)}
    />
  ));
}

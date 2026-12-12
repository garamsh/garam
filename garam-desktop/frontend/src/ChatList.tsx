import { Button } from "@garam/design/ui/button";
import { Input } from "@garam/design/ui/input";
import { PlusIcon, SearchIcon, XIcon } from "lucide-react";
import { useState } from "react";

import { DEFAULT_THREAD, type Participant, type Thread } from "./hub";
import { HubAvatar } from "./HubAvatar";
import { InColumn } from "./ListColumn";
import { useT } from "./i18n";

// The bots whose conversations the owner has: a row for each bot's
// default conversation and, indented under it, one for each topic.
// New finds a bot by name or where it runs and opens a topic with it.
export function ChatList({
  bots,
  topics,
  open,
  openThread = DEFAULT_THREAD,
  working,
  where,
  choose,
  create,
}: {
  bots: Participant[];
  // Each bot's open topics, by bot id.
  topics: ReadonlyMap<string, Thread[]>;
  open?: string;
  openThread?: string;
  // The ids of the bots with a task in hand.
  working: ReadonlySet<string>;
  // Where each bot runs, by id, once the core has said.
  where: ReadonlyMap<string, string>;
  choose: (bot: Participant, thread: string) => void;
  // Opens a new topic with the bot.
  create: (bot: Participant) => void;
}) {
  const t = useT();
  const [adding, setAdding] = useState(false);
  const [query, setQuery] = useState("");
  const found = bots.filter((bot) =>
    `${bot.name} ${where.get(bot.id) ?? ""}`
      .toLowerCase()
      .includes(query.trim().toLowerCase()),
  );
  const pick = (bot: Participant) => {
    create(bot);
    setAdding(false);
    setQuery("");
  };

  return (
    <InColumn>
      <nav
        aria-label={t("chat.list")}
        className="flex w-60 shrink-0 flex-col gap-2"
      >
        <Button
          variant={adding ? "secondary" : "outline"}
          size="sm"
          className="justify-start"
          aria-expanded={adding}
          onClick={() => setAdding(!adding)}
        >
          {adding ? <XIcon aria-hidden /> : <PlusIcon aria-hidden />}
          {t("chat.new")}
        </Button>
        {adding ? (
          <div className="flex flex-col gap-1 rounded-xl border bg-card p-2">
            <div className="relative">
              <SearchIcon
                aria-hidden
                className="pointer-events-none absolute top-1/2 left-2.5 size-3.5 -translate-y-1/2 text-muted-foreground"
              />
              <Input
                autoFocus
                aria-label={t("chat.find")}
                placeholder={t("chat.find")}
                className="pl-8"
                value={query}
                onChange={(event) => setQuery(event.target.value)}
              />
            </div>
            {found.length === 0 && (
              <p className="px-2 py-1.5 text-xs text-muted-foreground">
                {t("chat.noMatch")}
              </p>
            )}
            <ul aria-label={t("chat.bots")} className="flex flex-col">
              {found.map((bot) => (
                <li key={bot.id}>
                  <button
                    type="button"
                    onClick={() => pick(bot)}
                    className="flex w-full items-center gap-2 rounded-md px-2 py-1.5 text-left text-sm hover:bg-muted"
                  >
                    <HubAvatar id={bot.id} size={24} />
                    <span className="min-w-0 flex-1 truncate">{bot.name}</span>
                    <span className="shrink-0 text-xs text-muted-foreground">
                      {where.get(bot.id)}
                    </span>
                  </button>
                </li>
              ))}
            </ul>
          </div>
        ) : (
          <ul aria-label={t("chat.chats")} className="flex flex-col gap-0.5">
            {bots.map((bot) => (
              <li key={bot.id}>
                <ul aria-label={bot.name} className="flex flex-col gap-0.5">
                  <li>
                    <button
                      type="button"
                      aria-current={
                        (bot.id === open && openThread === DEFAULT_THREAD) ||
                        undefined
                      }
                      onClick={() => choose(bot, DEFAULT_THREAD)}
                      className="flex w-full items-center gap-2 rounded-md px-2 py-1.5 text-left text-sm hover:bg-muted aria-[current]:bg-muted aria-[current]:font-semibold"
                    >
                      <HubAvatar id={bot.id} size={24} />
                      <span className="min-w-0 flex-1 truncate">
                        {bot.name}
                      </span>
                      {working.has(bot.id) && (
                        <span
                          role="img"
                          aria-label={t("chat.working")}
                          className="size-2 shrink-0 rounded-full bg-ok"
                        />
                      )}
                    </button>
                  </li>
                  {(topics.get(bot.id) ?? []).map((topic) => (
                    <li key={topic.id}>
                      <button
                        type="button"
                        aria-current={
                          (bot.id === open && topic.id === openThread) ||
                          undefined
                        }
                        onClick={() => choose(bot, topic.id)}
                        className="flex w-full items-center rounded-md py-1.5 pr-2 pl-9 text-left text-sm text-muted-foreground hover:bg-muted aria-[current]:bg-muted aria-[current]:font-semibold aria-[current]:text-foreground"
                      >
                        <span className="min-w-0 flex-1 truncate">
                          {topic.title}
                        </span>
                      </button>
                    </li>
                  ))}
                </ul>
              </li>
            ))}
          </ul>
        )}
      </nav>
    </InColumn>
  );
}

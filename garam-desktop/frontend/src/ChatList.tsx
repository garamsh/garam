import { Button } from "@garam/design/ui/button";
import { Input } from "@garam/design/ui/input";
import { PlusIcon, SearchIcon, XIcon } from "lucide-react";
import { useState } from "react";

import type { Participant } from "./hub";
import { HubAvatar } from "./HubAvatar";

// The bots whose conversations the owner has, each as the row of its
// conversation, with New to find one by name or where it runs.
export function ChatList({
  bots,
  open,
  working,
  where,
  choose,
}: {
  bots: Participant[];
  open?: string;
  // The ids of the bots with a task in hand.
  working: ReadonlySet<string>;
  // Where each bot runs, by id, once the core has said.
  where: ReadonlyMap<string, string>;
  choose: (bot: Participant) => void;
}) {
  const [adding, setAdding] = useState(false);
  const [query, setQuery] = useState("");
  const found = bots.filter((bot) =>
    `${bot.name} ${where.get(bot.id) ?? ""}`
      .toLowerCase()
      .includes(query.trim().toLowerCase()),
  );
  const pick = (bot: Participant) => {
    choose(bot);
    setAdding(false);
    setQuery("");
  };

  return (
    <nav aria-label="Chat list" className="flex w-60 shrink-0 flex-col gap-2">
      <Button
        variant={adding ? "secondary" : "outline"}
        size="sm"
        className="justify-start"
        aria-expanded={adding}
        onClick={() => setAdding(!adding)}
      >
        {adding ? <XIcon aria-hidden /> : <PlusIcon aria-hidden />}
        New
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
              aria-label="Find a bot"
              placeholder="Find a bot"
              className="pl-8"
              value={query}
              onChange={(event) => setQuery(event.target.value)}
            />
          </div>
          {found.length === 0 && (
            <p className="px-2 py-1.5 text-xs text-muted-foreground">
              No bot matches
            </p>
          )}
          <ul aria-label="Bots" className="flex flex-col">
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
        <ul aria-label="Chats" className="flex flex-col gap-0.5">
          {bots.map((bot) => (
            <li key={bot.id}>
              <button
                type="button"
                aria-current={bot.id === open || undefined}
                onClick={() => choose(bot)}
                className="flex w-full items-center gap-2 rounded-md px-2 py-1.5 text-left text-sm hover:bg-muted aria-[current]:bg-muted aria-[current]:font-semibold"
              >
                <HubAvatar id={bot.id} size={24} />
                <span className="min-w-0 flex-1 truncate">{bot.name}</span>
                {working.has(bot.id) && (
                  <span
                    role="img"
                    aria-label="Working"
                    className="size-2 shrink-0 rounded-full bg-ok"
                  />
                )}
              </button>
            </li>
          ))}
        </ul>
      )}
    </nav>
  );
}

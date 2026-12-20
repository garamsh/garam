import { Input } from "@garam/design/ui/input";
import { SearchIcon } from "lucide-react";

import type { Participant, Sent } from "./hub";
import { HubAvatar } from "./HubAvatar";
import { InColumn } from "./ListColumn";
import { useFormat, useT } from "./i18n";
import { RowsLoading } from "./Loading";

// How long ago a message is written as a time, a weekday or a date: the
// time within the day, the weekday within the week.
export function sentWhen(
  at: string,
  now: Date,
  format: ReturnType<typeof useFormat>,
) {
  const day = 24 * 60 * 60 * 1000;
  const start = new Date(now).setHours(0, 0, 0, 0);
  const sent = new Date(at).getTime();
  if (sent >= start)
    return format.time(at, { hour: "numeric", minute: "2-digit" });
  if (sent >= start - 6 * day) return format.date(at, { weekday: "short" });
  return format.date(at, { month: "short", day: "numeric" });
}

// The chats the owner has, one for each bot it runs, the latest
// first: a row of the name, when the last message was sent and what
// it said, on one line. Finding opens a list of everyone to start a
// chat with.
export function ChatList({
  chats,
  everyone,
  last,
  open,
  working,
  where,
  finding,
  query,
  setQuery,
  stopFinding,
  choose,
  reading,
}: {
  // Those with a chat, in the order shown.
  chats: Participant[];
  // Those a chat can be started with, shown while finding.
  everyone: Participant[];
  // The latest message of each chat, by id.
  last: ReadonlyMap<string, Sent>;
  open?: string;
  // The ids of the bots with a task in hand.
  working: ReadonlySet<string>;
  // Where each bot runs, by id, once the core has said.
  where: ReadonlyMap<string, string>;
  finding: boolean;
  query: string;
  setQuery: (query: string) => void;
  // Puts the finding away, as Escape in its box does.
  stopFinding: () => void;
  choose: (one: Participant) => void;
  // Whether the chats are still being read.
  reading: boolean;
}) {
  const t = useT();
  const format = useFormat();
  const found = everyone.filter((one) =>
    `${one.name} ${where.get(one.id) ?? ""}`
      .toLowerCase()
      .includes(query.trim().toLowerCase()),
  );
  // With no chat yet, the fold under the menu stays closed.
  if (!reading && !finding && chats.length === 0) return null;
  return (
    <InColumn>
      <nav aria-label={t("chat.list")} className="flex flex-col gap-0.5">
        {finding && (
          <div className="mb-2 flex flex-col gap-1 rounded-xl border bg-card p-2 shadow-sm">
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
                onKeyDown={(event) => {
                  // An Escape that cancels an input method's
                  // composition is the input method's.
                  if (
                    event.key !== "Escape" ||
                    event.nativeEvent.isComposing ||
                    event.keyCode === 229
                  ) {
                    return;
                  }
                  stopFinding();
                }}
              />
            </div>
            {found.length === 0 && (
              <p className="px-2 py-1.5 text-sm text-muted-foreground">
                {t("chat.noMatch")}
              </p>
            )}
            <ul aria-label={t("chat.bots")} className="flex flex-col">
              {found.map((one) => (
                <li key={one.id}>
                  <button
                    type="button"
                    onClick={() => choose(one)}
                    className="flex h-9 w-full items-center gap-2 rounded-md px-2 text-left text-sm hover:bg-muted"
                  >
                    <HubAvatar id={one.id} size={24} />
                    <span className="min-w-0 flex-1 truncate">{one.name}</span>
                    <span className="shrink-0 text-xs text-muted-foreground">
                      {where.get(one.id)}
                    </span>
                  </button>
                </li>
              ))}
            </ul>
          </div>
        )}
        {reading && <RowsLoading />}
        <ul aria-label={t("chat.chats")} className="flex flex-col gap-0.5">
          {chats.map((one) => {
            const latest = last.get(one.id);
            return (
              <li key={one.id}>
                <button
                  type="button"
                  aria-current={one.id === open || undefined}
                  onClick={() => choose(one)}
                  className="flex w-full items-center gap-2.5 rounded-md px-2 py-1.5 text-left transition-colors hover:bg-sidebar-accent aria-[current]:bg-sidebar-accent"
                >
                  <HubAvatar id={one.id} size={28} />
                  <span className="flex min-w-0 flex-1 flex-col">
                    <span className="flex items-baseline gap-1.5">
                      <span className="min-w-0 truncate text-sm font-semibold">
                        {one.name}
                      </span>
                      {working.has(one.id) && (
                        <span
                          role="img"
                          aria-label={t("chat.working")}
                          className="size-2 shrink-0 self-center rounded-full bg-ok"
                        />
                      )}
                      {latest && (
                        <time
                          dateTime={latest.sentAt}
                          className="ml-auto shrink-0 text-xs text-muted-foreground"
                        >
                          {sentWhen(latest.sentAt, new Date(), format)}
                        </time>
                      )}
                    </span>
                    {latest && (
                      <span className="truncate text-xs text-muted-foreground">
                        {latest.body}
                      </span>
                    )}
                  </span>
                </button>
              </li>
            );
          })}
        </ul>
      </nav>
    </InColumn>
  );
}

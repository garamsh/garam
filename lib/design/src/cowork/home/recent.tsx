"use client";

import type { LucideIcon } from "lucide-react";
import { useEffect, useState } from "react";

import { BotAvatar } from "../../components/bot-avatar";
import { EmptyPane } from "../../components/empty-pane";
import { Rows } from "../../components/rows-loading";
import { lookOfAnswer } from "../../lib/bot-look";
import { Avatar, AvatarFallback } from "../../ui/avatar";
import { edited } from "./edited";

/** Someone a row shows the face of. */
export interface RecentFace {
  id: string;
  name: string;
  bot?: boolean;
  look?: Parameters<typeof lookOfAnswer>[0];
}

/** A document, a file or a task of the list of what changed last. */
export interface RecentRow {
  key: string;
  icon: LucideIcon;
  title: string;
  /** Where it is, or how far its tasks are. */
  line: string;
  faces: RecentFace[];
  at: string | number;
  open: () => void;
}

export interface RecentWords {
  empty: string;
  untitled: string;
  justNow: string;
  reading: string;
}

// As many faces as a row draws.
const MOST = 3;

/** What Cowork's first tab lists: the newest first, two lines a row. */
export function RecentList({
  words,
  locale,
  rows,
  failed,
  again,
}: {
  words: RecentWords;
  locale: string;
  /** Undefined while they are read. */
  rows: RecentRow[] | undefined;
  /** The read failed, which the app says above. */
  failed?: boolean;
  /** Reads the rows again, asked as the reader returns to the window. */
  again?: () => void;
}) {
  const [now, setNow] = useState(() => new Date());
  useEffect(() => {
    const tick = setInterval(() => setNow(new Date()), 60_000);
    return () => clearInterval(tick);
  }, []);
  useEffect(() => {
    if (!again) return;
    const back = () => {
      setNow(new Date());
      again();
    };
    window.addEventListener("focus", back);
    return () => window.removeEventListener("focus", back);
  }, [again]);
  if (!rows) return failed ? null : <Rows label={words.reading} />;
  if (rows.length === 0) return <EmptyPane line={words.empty} />;
  return (
    <ul className="@container -mx-3 flex flex-col">
      {rows.map((row) => (
        <li key={row.key}>
          <button
            type="button"
            onClick={row.open}
            className="flex min-h-15 w-full items-center gap-3 rounded-xl px-3 text-left hover:bg-muted/40 focus-visible:ring-2 focus-visible:ring-ring/50 focus-visible:outline-none"
          >
            <row.icon
              aria-hidden
              className="size-4 shrink-0 text-muted-foreground"
            />
            <span className="min-w-0 flex-1">
              <span className="block truncate text-name font-semibold">
                {row.title || words.untitled}
              </span>
              {row.line && (
                <span className="block truncate text-sm text-muted-foreground">
                  {row.line}
                </span>
              )}
            </span>
            <span className="flex shrink-0 -space-x-1.5">
              {row.faces.slice(0, MOST).map((face) => (
                <span
                  key={face.id}
                  title={face.name}
                  className="flex overflow-hidden rounded-full bg-muted ring-2 ring-background"
                >
                  {face.bot ? (
                    <BotAvatar
                      botId={face.id}
                      look={
                        face.look && lookOfAnswer(face.look, face.id)
                      }
                      size={24}
                      label={face.name}
                    />
                  ) : (
                    <Avatar className="size-6" aria-label={face.name}>
                      <AvatarFallback>{[...face.name][0]}</AvatarFallback>
                    </Avatar>
                  )}
                </span>
              ))}
            </span>
            <span className="w-22 shrink-0 text-right text-xs whitespace-nowrap text-muted-foreground @max-md:hidden">
              {edited(row.at, now, locale, words.justNow)}
            </span>
          </button>
        </li>
      ))}
    </ul>
  );
}

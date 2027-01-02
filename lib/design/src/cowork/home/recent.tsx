"use client";

import { PlusIcon, type LucideIcon } from "lucide-react";
import { useEffect, useState } from "react";

import { BotAvatar } from "../../components/bot-avatar";
import { Rows } from "../../components/rows-loading";
import { lookOfAnswer } from "../../lib/bot-look";
import { Avatar, AvatarFallback } from "../../ui/avatar";
import { Button } from "../../ui/button";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "../../ui/select";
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
  /** A file, not a page written here. */
  file?: boolean;
  open: () => void;
}

export interface RecentWords {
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
  first,
}: {
  words: RecentWords;
  locale: string;
  /** Undefined while they are read. */
  rows: RecentRow[] | undefined;
  /** The read failed, which the app says above. */
  failed?: boolean;
  /** Reads the rows again, asked as the reader returns to the window. */
  again?: () => void;
  /** Stands where there is nothing yet. */
  first: React.ReactNode;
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
  if (rows.length === 0) return first;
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
                      look={face.look && lookOfAnswer(face.look, face.id)}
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

export interface FirstUseWords {
  title: string;
  about: string;
  document: string;
  task: string;
}

/** What a person who has made nothing yet is asked to do first. */
export function FirstUse({
  words,
  onDocument,
  onTask,
}: {
  words: FirstUseWords;
  onDocument: () => void;
  /** Absent where the app gives no tasks. */
  onTask?: () => void;
}) {
  return (
    <div className="flex flex-col items-center gap-2 pt-24 text-center">
      <h2 className="text-xl font-semibold break-keep">{words.title}</h2>
      <p className="text-name break-keep text-muted-foreground">
        {words.about}
      </p>
      <div className="mt-4 flex flex-wrap justify-center gap-2">
        <Button size="lg" className="px-3" onClick={onDocument}>
          <PlusIcon aria-hidden />
          {words.document}
        </Button>
        {onTask && (
          <Button
            size="lg"
            variant="secondary"
            className="px-3"
            onClick={onTask}
          >
            {words.task}
          </Button>
        )}
      </div>
    </div>
  );
}

export type ListKind = "all" | "pages" | "files";
export type ListOrder = "changed" | "title";

export interface ListBarWords {
  kind: string;
  all: string;
  pages: string;
  files: string;
  order: string;
  changed: string;
  title: string;
}

/** Which kind the whole list shows, and in what order. */
export function ListBar({
  words,
  kind,
  onKind,
  order,
  onOrder,
}: {
  words: ListBarWords;
  kind: ListKind;
  onKind: (kind: ListKind) => void;
  order: ListOrder;
  onOrder: (order: ListOrder) => void;
}) {
  return (
    <div className="flex flex-wrap justify-end gap-2 py-1">
      <Select value={kind} onValueChange={(to) => onKind(to as ListKind)}>
        <SelectTrigger size="sm" aria-label={words.kind}>
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          <SelectItem value="all">{words.all}</SelectItem>
          <SelectItem value="pages">{words.pages}</SelectItem>
          <SelectItem value="files">{words.files}</SelectItem>
        </SelectContent>
      </Select>
      <Select value={order} onValueChange={(to) => onOrder(to as ListOrder)}>
        <SelectTrigger size="sm" aria-label={words.order}>
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          <SelectItem value="changed">{words.changed}</SelectItem>
          <SelectItem value="title">{words.title}</SelectItem>
        </SelectContent>
      </Select>
    </div>
  );
}

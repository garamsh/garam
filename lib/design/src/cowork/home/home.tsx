"use client";

import {
  CalendarIcon,
  type LucideIcon,
  SquareCheckBigIcon,
} from "lucide-react";
import type { ReactNode } from "react";

import { Rows } from "../../components/rows-loading";
import { ScreenAction, ScreenHead } from "../../components/screen-head";
import { Button } from "../../ui/button";
import { edited } from "./edited";

/** A page of the list of what changed last. */
export interface HomeRow {
  id: string;
  icon: LucideIcon;
  title: string;
  /** The title of the page above, where the reader may read it. */
  parent?: string;
  /** Who changed it last; none where the reader is the only writer. */
  who?: string;
  at: string | number;
}

/** A schedule or a to-do of the reader's. */
export interface AgendaRow {
  id: string;
  when: string;
  title: string;
  aside: string;
}

export interface HomeWords {
  newPage: string;
  empty: string;
  untitled: string;
  justNow: string;
  mySchedule: string;
  myTodos: string;
  reading: string;
}

/** Draws what opens a row, as the app opens pages: a link or a button. */
export type HomeOpen = (
  id: string,
  className: string,
  children: ReactNode,
) => ReactNode;

/**
 * What the Cowork and a person's own documents open on (ADR-0415): the
 * reader's schedules and to-dos where there are any, and the pages that
 * changed last.
 */
export function CoworkHome({
  title,
  lead,
  words,
  locale,
  now,
  timeZone,
  rows,
  schedule = [],
  todos = [],
  open,
  newPage,
  making = false,
}: {
  title: string;
  /** The app's menu button, in the bar of a narrow screen. */
  lead?: ReactNode;
  words: HomeWords;
  locale: string;
  now: Date;
  /** Named where the screen is drawn away from the reader's clock. */
  timeZone?: string;
  /** Undefined while they are read. */
  rows: HomeRow[] | undefined;
  schedule?: AgendaRow[];
  todos?: AgendaRow[];
  open: HomeOpen;
  /** Absent where the reader may make no page. */
  newPage?: () => void;
  making?: boolean;
}) {
  const empty = rows?.length === 0 && !schedule.length && !todos.length;
  return (
    <div className="flex min-h-full flex-1 flex-col gap-6 px-10 py-7.5 max-md:gap-4 max-md:px-4 max-md:pt-0 max-md:pb-4">
      <ScreenHead title={title} lead={lead}>
        {newPage && !empty && (
          <ScreenAction disabled={making} onClick={newPage}>
            {words.newPage}
          </ScreenAction>
        )}
      </ScreenHead>
      {empty ? (
        <div className="flex flex-1 flex-col items-center justify-center gap-4 py-12">
          <p className="text-sm text-muted-foreground">{words.empty}</p>
          {newPage && (
            <Button
              variant="outline"
              size="lg"
              disabled={making}
              onClick={newPage}
            >
              {words.newPage}
            </Button>
          )}
        </div>
      ) : (
        <>
          {(schedule.length > 0 || todos.length > 0) && (
            <div className="grid gap-3 md:grid-cols-2">
              <Agenda
                title={words.mySchedule}
                icon={CalendarIcon}
                rows={schedule}
                untitled={words.untitled}
                open={open}
              />
              <Agenda
                title={words.myTodos}
                icon={SquareCheckBigIcon}
                rows={todos}
                untitled={words.untitled}
                open={open}
              />
            </div>
          )}
          {rows === undefined ? (
            <Rows label={words.reading} avatar={false} />
          ) : (
            <ul className="flex flex-col">
              {rows.map((row) => (
                <li key={row.id} className="border-b">
                  {open(
                    row.id,
                    "flex h-9.25 w-full items-center gap-3 text-left text-sm hover:bg-muted/40 max-md:h-13",
                    <>
                      <row.icon
                        aria-hidden
                        className="size-4 shrink-0 text-muted-foreground"
                      />
                      <span className="flex min-w-0 flex-1 items-baseline gap-2">
                        <span className="truncate">
                          {row.title || words.untitled}
                        </span>
                        {row.parent && (
                          <span className="max-w-2/5 shrink-0 truncate text-[0.8125rem] text-muted-foreground">
                            {row.parent}
                          </span>
                        )}
                      </span>
                      {row.who !== undefined && (
                        <span className="w-24 shrink-0 truncate text-[0.8125rem] text-muted-foreground max-md:w-11">
                          {row.who}
                        </span>
                      )}
                      <span className="w-18 shrink-0 text-right text-[0.8125rem] whitespace-nowrap text-muted-foreground max-md:w-14.5">
                        {edited(row.at, now, locale, words.justNow, timeZone)}
                      </span>
                    </>,
                  )}
                </li>
              ))}
            </ul>
          )}
        </>
      )}
    </div>
  );
}

// One of the two cards, three rows of it; none where it has nothing.
function Agenda({
  title,
  icon: Icon,
  rows,
  untitled,
  open,
}: {
  title: string;
  icon: LucideIcon;
  rows: AgendaRow[];
  untitled: string;
  open: HomeOpen;
}) {
  if (!rows.length) return null;
  // A card whose rows have no time keeps no column for one.
  const timed = rows.some((row) => row.when !== "");
  return (
    <section
      aria-label={title}
      className="flex min-w-0 flex-col gap-2 rounded-lg border p-4"
    >
      <h2 className="flex items-center gap-2 text-sm font-semibold">
        <Icon aria-hidden className="size-4" />
        {title}
      </h2>
      <ul className="flex flex-col gap-1">
        {rows.slice(0, 3).map((row) => (
          <li key={row.id}>
            {open(
              row.id,
              "flex w-full items-baseline gap-3 text-left text-sm hover:underline",
              <>
                {timed && (
                  <span className="w-28 shrink-0 text-muted-foreground">
                    {row.when}
                  </span>
                )}
                <span className="min-w-0 flex-1 truncate font-semibold">
                  {row.title || untitled}
                </span>
                <span className="shrink-0 text-[0.8125rem] text-muted-foreground">
                  {row.aside}
                </span>
              </>,
            )}
          </li>
        ))}
      </ul>
    </section>
  );
}

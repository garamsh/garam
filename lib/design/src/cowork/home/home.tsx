"use client";

import type { LucideIcon } from "lucide-react";
import { type ReactNode, useEffect, useState } from "react";

import { EmptyPane } from "../../components/empty-pane";
import { Rows } from "../../components/rows-loading";
import { ScreenAction, ScreenHead } from "../../components/screen-head";
import { cn } from "../../lib/class-names";
import { Button } from "../../ui/button";
import { daysBefore, edited, saysYear } from "./edited";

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

export interface HomeWords {
  empty: string;
  untitled: string;
  justNow: string;
  reading: string;
  today: string;
  yesterday: string;
  week: string;
  earlier: string;
}

/** Draws what opens a row, as the app opens pages: a link or a button. */
export type HomeOpen = (
  id: string,
  className: string,
  children: ReactNode,
) => ReactNode;

/**
 * What the Cowork and a person's own documents open on (ADR-0415): the
 * pages that changed last, under the day they changed.
 */
export function CoworkHome({
  title,
  lead,
  words,
  locale,
  now: read,
  timeZone,
  rows,
  failed,
  more,
  again,
  create,
  unsaved,
  open,
}: {
  title: string;
  /** The app's menu button, in the bar of a narrow screen. */
  lead?: ReactNode;
  words: HomeWords;
  locale: string;
  /** When the rows were read; the times said move on from it. */
  now: Date;
  /** Named where the screen is drawn away from the reader's clock. */
  timeZone?: string;
  /** Undefined while they are read. */
  rows: HomeRow[] | undefined;
  /** The read failed, which the app says above; nothing is waited for. */
  failed?: boolean;
  /**
   * Given where the list stopped before it saw every page, so that what
   * it holds is not all: the way to look further, offered in place of the
   * empty line or at the list's end.
   */
  more?: { label: string; run: () => void };
  /** Reads the rows again, asked as the reader returns to the window. */
  again?: () => void;
  /**
   * Makes a page, offered under the empty line, and in the bar of a
   * narrow screen where the list holds anything.
   */
  create?: { label: string; run: () => void };
  /**
   * The pages with writing on this computer that is not saved, each to
   * open or discard (`useUnsaved`).
   */
  unsaved?: {
    title: string;
    discard: string;
    rows: { id: string; title: string }[];
    drop: (id: string) => void;
  };
  open: HomeOpen;
}) {
  const [clock, setClock] = useState(read);
  useEffect(() => {
    const tick = setInterval(() => setClock(new Date()), 60_000);
    return () => clearInterval(tick);
  }, []);
  const now = clock > read ? clock : read;
  useEffect(() => {
    if (!again) return;
    const back = () => {
      setClock(new Date());
      again();
    };
    window.addEventListener("focus", back);
    return () => window.removeEventListener("focus", back);
  }, [again]);
  // A span of days with no page is not named.
  const spans = [
    { name: words.today, upTo: 0 },
    { name: words.yesterday, upTo: 1 },
    { name: words.week, upTo: 7 },
    { name: words.earlier, upTo: Infinity },
  ];
  const groups = spans.map(({ name }) => ({ name, rows: [] as HomeRow[] }));
  const latest = [...(rows ?? [])].sort(
    (a, b) => new Date(b.at).getTime() - new Date(a.at).getTime(),
  );
  for (const row of latest) {
    const days = daysBefore(row.at, now, timeZone);
    groups[spans.findIndex((span) => days <= span.upTo)].rows.push(row);
  }
  // A date of another year says its year and needs the wider column,
  // which every row then takes so that the columns stay in line. The
  // column is as wide as its longest words, which would otherwise run
  // into who changed the page.
  const dated = latest.some((row) => saysYear(row.at, now, timeZone));
  return (
    <div className="flex min-h-full flex-1 flex-col gap-6 px-10 py-7 max-md:gap-4 max-md:px-4 max-md:pt-0 max-md:pb-4">
      <ScreenHead title={title} lead={lead}>
        {create && !(rows?.length === 0 && !more) && (
          <ScreenAction className="md:hidden" onClick={create.run}>
            {create.label}
          </ScreenAction>
        )}
      </ScreenHead>
      {unsaved && unsaved.rows.length > 0 && (
        <section aria-label={unsaved.title}>
          <h2 className="pb-0.5 text-xs font-normal text-muted-foreground">
            {unsaved.title}
          </h2>
          <ul className="flex flex-col">
            {unsaved.rows.map((row) => (
              <li
                key={row.id}
                className="flex h-11 items-center gap-2 border-b max-md:h-13"
              >
                {open(
                  row.id,
                  "flex h-full min-w-0 flex-1 items-center text-left text-sm hover:bg-muted/40",
                  <span className="truncate">
                    {row.title || words.untitled}
                  </span>,
                )}
                <Button
                  variant="ghost"
                  size="sm"
                  className="touch:h-11"
                  onClick={() => unsaved.drop(row.id)}
                >
                  {unsaved.discard}
                </Button>
              </li>
            ))}
          </ul>
        </section>
      )}
      {rows === undefined ? (
        !failed && <Rows label={words.reading} avatar={false} />
      ) : rows.length === 0 ? (
        more ? (
          <div className="flex flex-1 items-center justify-center py-12">
            <Button variant="outline" size="lg" onClick={more.run}>
              {more.label}
            </Button>
          </div>
        ) : (
          <EmptyPane line={words.empty} action={create} />
        )
      ) : (
        <div className="flex flex-col gap-5">
          {groups
            .filter((group) => group.rows.length > 0)
            .map((group) => (
              <section key={group.name} aria-label={group.name}>
                <h2 className="pb-0.5 text-xs font-normal text-muted-foreground">
                  {group.name}
                </h2>
                <ul className="flex flex-col">
                  {group.rows.map((row) => (
                    <li key={row.id} className="h-11 border-b max-md:h-13">
                      {open(
                        row.id,
                        "flex size-full items-center gap-3 text-left text-sm hover:bg-muted/40",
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
                              <span className="max-w-2/5 min-w-0 truncate text-xs text-muted-foreground">
                                {row.parent}
                              </span>
                            )}
                          </span>
                          {row.who !== undefined && (
                            <span className="w-24 shrink-0 truncate text-xs text-muted-foreground max-md:w-11">
                              {row.who}
                            </span>
                          )}
                          <span
                            className={cn(
                              "flex shrink-0 justify-end text-xs whitespace-nowrap text-muted-foreground",
                              dated ? "min-w-28" : "min-w-18",
                            )}
                          >
                            {edited(
                              row.at,
                              now,
                              locale,
                              words.justNow,
                              timeZone,
                            )}
                          </span>
                        </>,
                      )}
                    </li>
                  ))}
                </ul>
              </section>
            ))}
          {more && (
            <Button
              variant="ghost"
              size="lg"
              className="self-start text-muted-foreground"
              onClick={more.run}
            >
              {more.label}
            </Button>
          )}
        </div>
      )}
    </div>
  );
}

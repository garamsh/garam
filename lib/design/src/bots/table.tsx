import {
  ChevronDownIcon,
  ChevronsUpDownIcon,
  ChevronUpIcon,
} from "lucide-react";
import { type ReactNode, useEffect, useId, useRef, useState } from "react";

import { listedWorks, rowCount, useNow, type Work } from "../chat/work";
import { WorkCount, WorkName, WorkTime } from "../chat/work-rows";
import type { Say } from "../chat/words";
import { useLongPress } from "../hooks/use-long-press";
import { useMedia } from "../hooks/use-media";
import { Button } from "../ui/button";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "../ui/select";
import { useEnv } from "./env";

// One bot as the Bots screen lists it.
export type Row = {
  id: string;
  name: string;
  avatar: ReactNode;
  // What the app marks the name with, a star.
  mark?: ReactNode;
  // What else is said of the bot beside its name.
  note?: string;
  // How it is: the dot, and the word after it.
  dot: ReactNode;
  word: string;
  // The company and model it runs on, in words; the column is drawn
  // where a row names one.
  ai?: string;
  place?: ReactNode;
  // The same place in words, which the list is filtered and sorted by.
  where?: string;
  pickable?: boolean;
  // The row's own menu, at its end. Its trigger is marked `data-more`,
  // which a right click or a long press on the row opens.
  menu?: ReactNode;
  // What the bot does and did: beside the word stands the number of
  // rows that open under the bot's line.
  works?: {
    all: readonly Work[];
    say: Say;
    time: (at: string) => string;
    open?: (id: string) => void;
  };
};

export type Group = { label?: string; rows: Row[] };

// The bots picked among those that may be. A bot no longer listed is no
// longer picked, so one deleted and made again under its name comes
// back unpicked.
export function usePicked(pickable: string[]) {
  const [picked, setPicked] = useState<ReadonlySet<string>>(new Set());
  const listed = pickable.join("\n");
  const [seen, setSeen] = useState(listed);
  if (seen !== listed) {
    setSeen(listed);
    const ids = new Set(listed.split("\n"));
    setPicked(new Set([...picked].filter((id) => ids.has(id))));
  }
  return [picked, setPicked] as const;
}

// A row's bot: what opens its profile, or its name alone.
function Name({
  row,
  chosen,
  choose,
}: {
  row: Row;
  chosen?: string;
  choose?: (id: string) => void;
}) {
  const style =
    "inline-flex min-w-0 max-w-full items-center gap-2.5 rounded-md py-1 text-left align-middle font-medium sm:mr-2 sm:pr-2";
  const inside = (
    <>
      {row.avatar}
      <span title={row.name} className="min-w-0 truncate">
        {row.name}
      </span>
      {row.mark}
    </>
  );
  if (!choose) return <span className={style}>{inside}</span>;
  return (
    <button
      type="button"
      onClick={() => choose(row.id)}
      aria-current={row.id === chosen || undefined}
      className={`${style} hover:underline`}
    >
      {inside}
    </button>
  );
}

// Where the table is narrow, what a bot does takes what the other columns
// leave and is cut to that, so a long name moves no column out of sight.
const STATE_COLUMN = "md:max-xl:w-full md:max-xl:max-w-0";

// How the list is laid out at this width.
type Layout = {
  picking: boolean;
  // Whether the AI and the end columns are drawn.
  ai: boolean;
  end: boolean;
  // Whether each bot is stacked, as on a phone.
  stacked: boolean;
};

// One bot's line, and under it the rows of its works once their number
// is pressed. Where it has a menu, a right click or a finger held on the
// line opens that same menu.
function Line({
  row,
  menu,
  layout,
  className,
  children,
}: {
  row: Row;
  menu: boolean;
  layout: Layout;
  className: string;
  children: (count: ReactNode) => ReactNode;
}) {
  const { t } = useEnv();
  const press = useLongPress();
  const base = useId();
  const [open, setOpen] = useState(false);
  const all = row.works?.all ?? [];
  const now = useNow(
    all.some((work) => work.state === "running"),
    all.length > 0,
  );
  const listed = listedWorks(all, now);
  const count = rowCount(listed);
  // A number that left and came back comes back folded.
  if (open && count === 0) setOpen(false);
  const shown = open && count > 0;
  return (
    <>
      <tr
        {...(menu ? press : {})}
        className={`${className} ${shown ? "border-b-0" : ""} ${menu ? "touch:select-none touch:[-webkit-touch-callout:none]" : ""}`}
      >
        {children(
          <WorkCount
            count={count}
            open={shown}
            toggle={() => setOpen(!shown)}
            label={t(shown ? "bots.worksFold" : "bots.works", {
              name: row.name,
              count,
            })}
            // By place: a work's own id may not be a valid one here.
            controls={listed.map((_, at) => `${base}-${at}`).join(" ")}
          />,
        )}
      </tr>
      {shown &&
        listed.map((work, at) => (
          <WorkLineRow
            key={work.id}
            id={`${base}-${at}`}
            work={work}
            works={row.works!}
            now={now}
            layout={layout}
            last={at === listed.length - 1}
          />
        ))}
    </>
  );
}

// One work under its bot's line, its time in the AI column where that is
// drawn and after its name where not. A screen reader hears it after the
// name in both, so never as what the bot's AI is.
function WorkLineRow({
  id,
  work,
  works,
  now,
  layout,
  last,
}: {
  id: string;
  work: Work;
  works: NonNullable<Row["works"]>;
  now: number;
  layout: Layout;
  last: boolean;
}) {
  const { say, time, open } = works;
  const apart = layout.ai && !layout.stacked;
  const when = (
    <WorkTime
      work={work}
      now={now}
      say={say}
      at={(ended) => say("work.endedAt", { time: time(ended) })}
    />
  );
  const inside = (
    <>
      <WorkName work={work} say={say} />
      {apart ? <span className="sr-only">{when}</span> : when}
    </>
  );
  const row =
    "flex min-h-8 w-full min-w-0 items-center gap-2.25 rounded-row px-2 text-left text-xs max-md:min-h-11 max-md:text-read";
  const gap = last ? "pb-2.5" : "";
  return (
    <tr
      id={id}
      // The time's cell opens it too; a press of the button bubbles here.
      onClick={open && (() => open(work.id))}
      className={`max-md:block ${last ? "border-b" : ""} ${open ? "cursor-pointer" : ""}`}
    >
      {!layout.stacked && (
        <>
          {layout.picking && <td />}
          <td />
        </>
      )}
      <td
        className={`px-2 sm:px-2 lg:px-3 max-md:block ${STATE_COLUMN} ${gap}`}
      >
        <div className="border-l pl-1 max-md:ml-6.5">
          {open ? (
            <button
              type="button"
              className={`${row} outline-none hover:bg-muted focus-visible:ring-3 focus-visible:ring-ring/50`}
            >
              {inside}
            </button>
          ) : (
            <div className={row}>{inside}</div>
          )}
        </div>
      </td>
      {apart && (
        <td className={`px-2 sm:px-2 lg:px-3 ${gap}`}>
          <span aria-hidden>{when}</span>
        </td>
      )}
      {!layout.stacked && (
        <>
          <td />
          {layout.end && <td />}
        </>
      )}
    </tr>
  );
}

type Column = "bots.name" | "bots.state" | "bots.ai" | "bots.where";

type Sort = { column: Column; down: boolean };

const SAID = {
  "bots.name": "name",
  "bots.state": "word",
  "bots.ai": "ai",
  "bots.where": "where",
} as const;

// The rows of one group in the order asked for; as given until a column
// is chosen.
function sorted(rows: Row[], sort?: Sort) {
  if (!sort) return rows;
  const said = (row: Row) => row[SAID[sort.column]] ?? "";
  return [...rows].sort(
    (a, b) => said(a).localeCompare(said(b)) * (sort.down ? -1 : 1),
  );
}

// The least each column takes where there is room, its padding not
// counted; the name takes the rest. It is the heading that carries it:
// a width on the cell gives way to the name's.
const WIDTHS: Record<Column, string> = {
  "bots.name": "xl:min-w-28",
  "bots.state": "md:min-w-20 xl:min-w-39.5",
  "bots.ai": "xl:min-w-39.5",
  "bots.where": "xl:min-w-59.5",
};

// Which place's bots are listed; no value of a select may be empty, so
// every place has one of its own that no place is named.
const EVERYWHERE = "\u0000";

// The box a row is picked by: an empty one is an outline alone, and the
// browser draws the mark in a ticked one.
const BOX =
  "size-4 align-middle accent-primary not-checked:not-indeterminate:appearance-none not-checked:not-indeterminate:rounded-sm not-checked:not-indeterminate:border not-checked:not-indeterminate:border-input";

// Every bot at once, how each is and where it runs (ADR-0365). Rows are
// picked together where the app has something to do with several.
export function BotsTable({
  groups,
  chosen,
  choose,
  selection,
  status,
}: {
  groups: Group[];
  // The row whose profile is open.
  chosen?: string;
  // Opens a row's profile; absent where a row holds all there is.
  choose?: (id: string) => void;
  selection?: {
    picked: ReadonlySet<string>;
    pick: (next: ReadonlySet<string>) => void;
    // What can be done with the picked, drawn over the list.
    actions: ReactNode;
  };
  // What is said between the actions and the list.
  status?: ReactNode;
}) {
  const { t } = useEnv();
  const listed = groups.flatMap((group) => group.rows);
  const places = [
    ...new Set(listed.flatMap((row) => (row.where ? [row.where] : []))),
  ].sort((a, b) => a.localeCompare(b));
  const [chosenPlace, setPlace] = useState(EVERYWHERE);
  // A place with no bot left is no longer one to list by.
  const place = places.includes(chosenPlace) ? chosenPlace : EVERYWHERE;
  const [sort, setSort] = useState<Sort>();
  const within = (row: Row) => place === EVERYWHERE || row.where === place;
  const shown = groups
    .map((group) => ({
      label: group.label,
      rows: sorted(group.rows.filter(within), sort),
    }))
    .filter((group) => group.rows.length > 0);
  const rows = shown.flatMap((group) => group.rows);
  const pickable = rows.filter((row) => row.pickable);
  const count = pickable.filter((row) => selection?.picked.has(row.id)).length;
  const all = pickable.length > 0 && count === pickable.length;
  const stacked = useMedia("(max-width: 47.999rem)");
  const narrow = useMedia("(max-width: 79.999rem)");
  // Beside an open profile there is room for the AI only on a wide
  // window; the profile says it.
  const withAI =
    listed.some((row) => row.ai !== undefined) && !(chosen && narrow);
  const columns: Column[] = [
    "bots.name",
    "bots.state",
    ...(withAI ? ["bots.ai" as const] : []),
    "bots.where",
  ];
  // An empty end column gives way below a wide window; one holding a
  // menu only where the rows stack.
  const menus = listed.some((row) => row.menu);
  const withEnd = menus || !narrow;
  const end = "max-md:hidden";
  // Some picked and not all: the box over the list says so.
  const pickAll = useRef<HTMLInputElement>(null);
  useEffect(() => {
    if (pickAll.current) pickAll.current.indeterminate = count > 0 && !all;
  });
  const pick = (id: string, on: boolean) => {
    const next = new Set(selection!.picked);
    if (on) next.add(id);
    else next.delete(id);
    selection!.pick(next);
  };
  // A bot filtered out of sight is no longer picked, so nothing is done
  // with a bot that is not seen.
  const listAt = (next: string) => {
    setPlace(next);
    if (!selection || next === EVERYWHERE) return;
    const kept = listed.filter(
      (row) => row.where === next && selection.picked.has(row.id),
    );
    selection.pick(new Set(kept.map((row) => row.id)));
  };
  return (
    <>
      {selection && count > 0 && (
        <div
          role="toolbar"
          aria-label={t("bots.picked", { count })}
          className="flex h-11 items-center gap-2 rounded-xl border bg-muted pr-2 pl-4"
        >
          <span className="mr-1.5 text-sm font-semibold">
            {t("bots.picked", { count })}
          </span>
          {selection.actions}
          <span className="flex-1" />
          <Button
            size="sm"
            variant="ghost"
            onClick={() => selection.pick(new Set())}
          >
            {t("bots.clear")}
          </Button>
        </div>
      )}
      {status}
      {places.length > 0 && (
        <div className="flex items-center gap-2 text-sm text-muted-foreground">
          <span aria-hidden>{t("bots.where")}</span>
          <Select value={place} onValueChange={listAt}>
            <SelectTrigger
              size="sm"
              aria-label={t("bots.where")}
              className="w-36 text-foreground"
            >
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value={EVERYWHERE}>{t("bots.everywhere")}</SelectItem>
              {places.map((name) => (
                <SelectItem key={name} value={name}>
                  {name}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </div>
      )}
      {/* A narrow screen stacks each bot: its name, and under it how it
          is and where it runs. */}
      <table className="w-full border-collapse text-sm max-md:block">
        <thead className="max-md:block">
          <tr className="h-9 border-b text-left text-[13px] text-muted-foreground max-md:flex max-md:items-center">
            {selection && (
              <th className="w-10 px-3 font-medium max-md:shrink-0">
                {pickable.length > 0 && (
                  <input
                    ref={pickAll}
                    type="checkbox"
                    aria-label={t("bots.pickAll")}
                    checked={all}
                    onChange={(event) =>
                      selection.pick(
                        new Set(
                          event.target.checked
                            ? pickable.map((row) => row.id)
                            : [],
                        ),
                      )
                    }
                    className={BOX}
                  />
                )}
              </th>
            )}
            {columns.map((column) => (
              <th
                key={column}
                aria-sort={
                  sort?.column !== column
                    ? undefined
                    : sort.down
                      ? "descending"
                      : "ascending"
                }
                className={`px-2 font-medium sm:px-2 lg:px-3 ${column === "bots.name" ? "" : "max-md:hidden"}`}
              >
                <button
                  type="button"
                  onClick={() =>
                    setSort({
                      column,
                      down: sort?.column === column && !sort.down,
                    })
                  }
                  // Beside an open profile there is only the room the
                  // names need.
                  className={`inline-flex items-center gap-1.5 rounded-sm whitespace-nowrap hover:text-foreground ${column === "bots.name" || !chosen ? WIDTHS[column] : ""}`}
                >
                  {t(column)}
                  {sort?.column !== column ? (
                    <ChevronsUpDownIcon aria-hidden className="size-3" />
                  ) : sort.down ? (
                    <ChevronDownIcon aria-hidden className="size-3" />
                  ) : (
                    <ChevronUpIcon aria-hidden className="size-3" />
                  )}
                </button>
              </th>
            ))}
            {/* The end of each row, where a row's own menu stands. */}
            {menus ? (
              <th className={`w-12 ${end}`}>
                <span className="sr-only">{t("bots.menu")}</span>
              </th>
            ) : (
              withEnd && <th aria-hidden className={`w-12 ${end}`} />
            )}
          </tr>
        </thead>
        {shown.map((group) => (
          <tbody key={group.label ?? ""} className="max-md:block">
            {group.label && (
              <tr className="border-b max-md:block">
                <th
                  colSpan={
                    columns.length + (selection ? 1 : 0) + (withEnd ? 1 : 0)
                  }
                  scope="colgroup"
                  className="px-3 pt-4 pb-1 text-left text-caption font-medium text-muted-foreground max-md:block"
                >
                  {group.label}
                </th>
              </tr>
            )}
            {group.rows.map((row) => (
              <Line
                key={row.id}
                row={row}
                layout={{
                  picking: !!selection,
                  ai: withAI,
                  end: withEnd,
                  stacked,
                }}
                menu={!!row.menu}
                className={`h-13 border-b max-md:relative max-md:flex max-md:h-auto max-md:flex-wrap max-md:items-center max-md:px-3 max-md:pt-3.5 max-md:pb-2.75 ${row.id === chosen ? "bg-muted/50" : ""}`}
              >
                {(count) => (
                  <>
                    {selection && (
                      <td className="px-2 sm:px-2 lg:px-3 max-md:w-10 max-md:shrink-0 max-md:px-0">
                        {row.pickable && (
                          <input
                            type="checkbox"
                            aria-label={t("bots.pick", { name: row.name })}
                            checked={selection.picked.has(row.id)}
                            onChange={(event) =>
                              pick(row.id, event.target.checked)
                            }
                            className={BOX}
                          />
                        )}
                      </td>
                    )}
                    <td
                      className={`px-2 sm:px-2 lg:px-3 md:w-full md:max-w-0 md:whitespace-nowrap md:max-xl:w-auto md:max-xl:max-w-none max-md:min-w-0 max-md:px-0 ${row.menu ? "max-md:pr-10" : ""} ${selection ? "max-md:basis-[calc(100%-2.5rem)]" : "max-md:basis-full"}`}
                    >
                      <span className="flex min-w-0 items-center md:max-xl:max-w-32">
                        <Name row={row} chosen={chosen} choose={choose} />
                        {row.note && (
                          <span className="inline-flex h-5 shrink-0 items-center rounded-full bg-muted px-2 text-xs font-medium text-muted-foreground">
                            {row.note}
                          </span>
                        )}
                      </span>
                    </td>
                    <td
                      className={`px-2 sm:px-2 lg:px-3 max-md:mt-2 max-md:px-0 ${STATE_COLUMN} ${selection ? "max-md:ml-19.5" : "max-md:ml-9.5"}`}
                    >
                      <span className="flex items-center gap-1.5 whitespace-nowrap">
                        {row.dot}
                        <span title={row.word} className="min-w-0 truncate">
                          {row.word}
                        </span>
                        {count}
                      </span>
                    </td>
                    {withAI && (
                      <td className="px-2 text-muted-foreground max-md:hidden sm:px-2 lg:px-3">
                        <div
                          title={row.ai}
                          className="max-w-52 truncate md:max-xl:max-w-32"
                        >
                          {row.ai}
                        </div>
                      </td>
                    )}
                    <td className="px-2 sm:px-2 lg:px-3 max-md:mt-2 max-md:ml-3 max-md:min-w-0 max-md:px-0">
                      {/* Its own width, or the name column takes all
                      but a letter of it. */}
                      <div className="flex max-w-56 md:w-max">{row.place}</div>
                    </td>
                    {row.menu ? (
                      // On a narrow screen it stands beside the name.
                      <td className="px-2 text-right max-md:absolute max-md:top-3.5 max-md:right-1 max-md:flex max-md:h-9 max-md:items-center max-md:p-0">
                        {row.menu}
                      </td>
                    ) : (
                      // Under a heading it is still a cell of that column.
                      withEnd && (
                        <td aria-hidden={!menus || undefined} className={end} />
                      )
                    )}
                  </>
                )}
              </Line>
            ))}
          </tbody>
        ))}
      </table>
    </>
  );
}

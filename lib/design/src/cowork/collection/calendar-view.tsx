import { ChevronLeftIcon, ChevronRightIcon, PlusIcon } from "lucide-react";
import { useEffect, useRef, useState } from "react";

import { cn } from "../../lib/utils";
import { useDesign, useT } from "../env/env";
import { reveal } from "../env/design";
import { isoDay, isSpan, spanDays } from "../props/kinds";
import type { ViewProps } from "./actions";
import { NewRow, Title } from "./shared";

export function CalendarView({
  page,
  isDefault,
  children,
  actions,
  readOnly,
  fresh,
  done,
  create,
  drag,
  setDrag,
}: ViewProps) {
  const { t, lang } = useT();
  const design = useDesign();
  const date =
    page.sheet.find((d) => d.id === page.dateProp && d.kind === "date") ??
    page.sheet.find((d) => d.kind === "date");
  const [month, setMonth] = useState(() => {
    const d = new Date();
    return new Date(d.getFullYear(), d.getMonth(), 1);
  });
  const [over, setOver] = useState<string | null>(null);
  const making = useRef(false);

  // A calendar needs a date to place pages on; the first calendar of a
  // page makes one, and one only looked at offers to.
  const make = () => {
    if (date || readOnly || making.current) return;
    making.current = true;
    void Promise.resolve(actions.addProp(t("kind.date"), "date"))
      .then((made) => actions.setDateProp(made.id))
      .finally(() => {
        making.current = false;
      });
  };
  const makeNow = useRef(make);
  useEffect(() => {
    makeNow.current = make;
  });
  useEffect(() => {
    if (isDefault) makeNow.current();
  }, [isDefault, date, readOnly]);

  const first = new Date(month);
  first.setDate(1 - first.getDay());
  const last = new Date(first);
  last.setDate(first.getDate() + 41);
  const from = isoDay(first);
  const to = isoDay(last);
  const tell = useRef(actions.showDays);
  useEffect(() => {
    tell.current = actions.showDays;
  });
  useEffect(() => {
    tell.current?.({ from, to });
  }, [from, to]);

  if (!date)
    return readOnly || isDefault ? null : (
      <NewRow label={`${t("addProperty")}: ${t("kind.date")}`} onClick={make} />
    );

  const days = Array.from({ length: 42 }, (_, i) => {
    const d = new Date(first);
    d.setDate(first.getDate() + i);
    return d;
  });
  const today = isoDay(new Date());
  const weekday = new Intl.DateTimeFormat(lang === "ko" ? "ko-KR" : "en-US", {
    weekday: "short",
  });
  const title = new Intl.DateTimeFormat(lang === "ko" ? "ko-KR" : "en-US", {
    year: "numeric",
    month: "long",
  }).format(month);
  const shift = (n: number) =>
    setMonth(new Date(month.getFullYear(), month.getMonth() + n, 1));
  const undated = children.filter((c) => !c.values[date.id]);

  return (
    <div>
      <div className="mb-2 flex items-center gap-1">
        <h3 className="mr-2 text-base font-semibold">{title}</h3>
        <span className="flex items-center gap-0.5">
          <button
            type="button"
            aria-label={t("prevMonth")}
            onClick={() => shift(-1)}
            className="flex size-7 items-center justify-center rounded text-muted-foreground hover:bg-muted touch:size-11"
          >
            <ChevronLeftIcon className="size-4" />
          </button>
          <button
            type="button"
            onClick={() => {
              const d = new Date();
              setMonth(new Date(d.getFullYear(), d.getMonth(), 1));
            }}
            className="flex h-7 items-center rounded px-1.5 text-sm text-muted-foreground hover:bg-muted touch:h-11 touch:min-w-11 touch:justify-center touch:px-3"
          >
            {t("today")}
          </button>
          <button
            type="button"
            aria-label={t("nextMonth")}
            onClick={() => shift(1)}
            className="flex size-7 items-center justify-center rounded text-muted-foreground hover:bg-muted touch:size-11"
          >
            <ChevronRightIcon className="size-4" />
          </button>
        </span>
      </div>
      <div className="grid grid-cols-7 border-t border-l border-border/60 text-sm">
        {days.slice(0, 7).map((d) => (
          <div
            key={`h${d.getDay()}`}
            className="border-r border-b border-border/60 px-2 py-1 text-xs text-muted-foreground"
          >
            {weekday.format(d)}
          </div>
        ))}
        {days.map((d) => {
          const iso = isoDay(d);
          const inMonth = d.getMonth() === month.getMonth();
          const items = children.filter((c) => {
            const span = spanDays(c.values[date.id]);
            return span !== null && span[0] <= iso && iso <= span[1];
          });
          return (
            <div
              key={iso}
              onDragOver={(e) => {
                if (drag?.kind !== "card") return;
                e.preventDefault();
                setOver(iso);
              }}
              onDrop={() => {
                if (drag?.kind === "card") {
                  // A span keeps its length and moves to start here.
                  const was = children.find((c) => c.id === drag.id)?.values[
                    date.id
                  ];
                  const span = spanDays(was);
                  if (span && isSpan(was)) {
                    const length =
                      (Date.parse(span[1]) - Date.parse(span[0])) / 86400000;
                    const end = new Date(Date.parse(iso));
                    end.setDate(end.getDate() + length);
                    actions.setValue(drag.id, date.id, {
                      start: iso + was.start.slice(10),
                      end: was.end
                        ? isoDay(end) + was.end.slice(10)
                        : undefined,
                    });
                  } else actions.setValue(drag.id, date.id, { start: iso });
                }
                setOver(null);
                setDrag(null);
              }}
              className={cn(
                "group/item relative flex min-h-24 flex-col gap-1 border-r border-b border-border/60 p-1",
                !inMonth && "bg-muted/25",
                over === iso && "bg-primary/6",
              )}
            >
              <div className="flex items-center justify-between px-1">
                <span
                  className={cn(
                    "text-xs tabular-nums",
                    inMonth ? "text-muted-foreground" : "text-muted-foreground",
                    iso === today &&
                      "flex size-5 items-center justify-center rounded-full bg-primary font-semibold text-primary-foreground",
                  )}
                >
                  {d.getDate()}
                </span>
                {!readOnly && (
                  <button
                    type="button"
                    aria-label={t("newPage")}
                    onClick={() => create({ [date.id]: { start: iso } })}
                    className={cn(
                      "flex size-6 shrink-0 items-center justify-center rounded text-muted-foreground hover:bg-muted touch:size-11 max-sm:hidden",
                      reveal(design, "item"),
                    )}
                  >
                    <PlusIcon className="size-3.5" />
                  </button>
                )}
              </div>
              {/* A narrow screen has no room for a plus in each day or
                  for titles: the day is one target, and what it holds
                  shows as a dot and a count. */}
              {!readOnly && (
                <button
                  type="button"
                  aria-label={`${t("newPage")} · ${iso}`}
                  onClick={() => create({ [date.id]: { start: iso } })}
                  className="absolute inset-0 sm:hidden"
                />
              )}
              {items.length > 0 && (
                <span
                  aria-label={String(items.length)}
                  className="pointer-events-none flex items-center gap-1 px-1 text-xs text-muted-foreground tabular-nums sm:hidden"
                >
                  <span className="size-1.5 rounded-full bg-primary" />
                  {items.length}
                </span>
              )}
              {items.map((c) => (
                <div
                  key={c.id}
                  draggable={!readOnly && c.id !== fresh}
                  onDragStart={() => setDrag({ kind: "card", id: c.id })}
                  className={cn(
                    "cursor-grab truncate rounded bg-primary/8 px-1.5 py-0.5 text-[0.8125rem] active:cursor-grabbing",
                    c.id !== fresh && "max-sm:hidden",
                    drag?.id === c.id && "opacity-40",
                  )}
                >
                  <Title
                    actions={actions}
                    item={c}
                    editing={c.id === fresh}
                    done={done}
                    className="min-h-6 w-full touch:min-h-11"
                  />
                </div>
              ))}
            </div>
          );
        })}
      </div>
      {undated.length > 0 && (
        <div className="mt-3 flex flex-wrap gap-1.5 text-sm text-muted-foreground">
          {undated.map((c) => (
            <span
              key={c.id}
              draggable={!readOnly}
              onDragStart={() => setDrag({ kind: "card", id: c.id })}
              className="cursor-grab rounded bg-muted/60 px-2 py-0.5"
            >
              <Title
                actions={actions}
                item={c}
                editing={c.id === fresh}
                done={done}
                className="min-h-6 touch:min-h-11"
              />
            </span>
          ))}
        </div>
      )}
    </div>
  );
}

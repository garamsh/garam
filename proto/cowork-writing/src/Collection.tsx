import { cn } from "@garam/design/lib/utils";
import {
  ArrowUpRightIcon,
  ChevronLeftIcon,
  ChevronRightIcon,
  GripVerticalIcon,
  PlusIcon,
} from "lucide-react";
import { type DragEvent, useEffect, useMemo, useState } from "react";

import { useApp } from "./app-context";
import { reveal } from "./design";
import { Editable } from "./Editable";
import { ago, useT } from "./i18n";
import { VIEW_KEYS, VIEWS } from "./keys";
import {
  childrenOf,
  isoDay,
  isSpan,
  type Page,
  PEOPLE,
  type PropDef,
  spanDays,
  STATUSES,
  type Value,
  ME,
} from "./model";
import { Face, person, useName } from "./People";
import {
  AddProp,
  optionTone,
  PropName,
  PropValue,
  STATUS_DOT,
  ValueText,
} from "./Props";
import { ScrollRow } from "./ScrollRow";
import { useStore } from "./store";

interface Drag {
  kind: "row" | "card" | "column" | "prop";
  id: string;
}

// A page's children shown as one collection: the same pages as a list,
// a table, a board or a calendar, switched by a word that shows on
// hover. Nothing about the pages changes with the view.
export function Collection({
  page,
  readOnly,
}: {
  page: Page;
  readOnly: boolean;
}) {
  const { t } = useT();
  const { state, act } = useStore();
  const children = childrenOf(state, page.id);
  const [fresh, setFresh] = useState<string>();
  const [drag, setDrag] = useState<Drag | null>(null);

  const create = (values: Record<string, Value> = {}) => {
    const id = act.createPage(page.id, { values });
    setFresh(id);
  };

  const props = {
    page,
    children,
    readOnly,
    fresh,
    done: () => setFresh(undefined),
    create,
    drag,
    setDrag,
  };

  return (
    <section
      aria-label={t(`view.${page.view}`)}
      className="group/head mt-10 animate-in duration-150 fade-in-0"
      onDragEnd={() => setDrag(null)}
    >
      <div
        role="tablist"
        aria-label={t("viewAs", { view: "" })}
        className="mb-2 flex items-center gap-1 text-sm"
      >
        {VIEWS.map((v, i) => (
          <button
            key={v}
            type="button"
            role="tab"
            aria-selected={page.view === v}
            aria-keyshortcuts={`Control+Alt+${i + 1}`}
            title={`${t(`view.${v}`)} · ${VIEW_KEYS[i]}`}
            onClick={() => act.setView(page.id, v)}
            className={cn(
              "flex h-7 items-center justify-center gap-2 rounded px-2 touch:h-11 touch:min-w-11 touch:px-3",
              page.view === v
                ? "bg-muted font-medium text-foreground"
                : "text-muted-foreground hover:text-foreground",
            )}
          >
            {t(`view.${v}`)}
          </button>
        ))}
      </div>
      <div key={page.view} className="animate-in duration-150 fade-in-0">
        {page.view === "list" && <ListView {...props} />}
        {page.view === "table" && <TableView {...props} />}
        {page.view === "board" && <BoardView {...props} />}
        {page.view === "calendar" && <CalendarView {...props} />}
      </div>
    </section>
  );
}

interface ViewProps {
  page: Page;
  children: Page[];
  readOnly: boolean;
  fresh?: string;
  done: () => void;
  create: (values?: Record<string, Value>) => void;
  drag: Drag | null;
  setDrag: (d: Drag | null) => void;
}

// A child's title, written where it is shown when it was just made.
function Title({
  item,
  editing,
  done,
  className,
}: {
  item: Page;
  editing: boolean;
  done: () => void;
  className?: string;
}) {
  const { t } = useT();
  const { act } = useStore();
  const app = useApp();
  if (editing)
    return (
      <Editable
        plain
        html={item.title}
        label={t("untitled")}
        placeholder={t("untitled")}
        onChange={(v) => act.setTitle(item.id, v)}
        onKeyDown={(e) => {
          if (e.nativeEvent.isComposing || e.keyCode === 229) return;
          if (e.key === "Enter" || e.key === "Escape") {
            e.preventDefault();
            done();
          }
        }}
        ref={(el) => {
          if (el && document.activeElement !== el) {
            el.focus();
            el.addEventListener("blur", done, { once: true });
          }
        }}
        className={cn(
          "data-[empty=true]:before:content-[attr(data-placeholder)]",
          className,
        )}
      />
    );
  return (
    <button
      type="button"
      onClick={() => app.go(item.id)}
      className={cn(
        "min-w-0 truncate text-left",
        !item.title && "text-muted-foreground",
        className,
      )}
    >
      {item.title || t("untitled")}
    </button>
  );
}

function NewRow({
  onClick,
  className,
}: {
  onClick: () => void;
  className?: string;
}) {
  const { t } = useT();
  return (
    <button
      type="button"
      onClick={onClick}
      className={cn(
        "flex h-8 w-full items-center gap-1.5 rounded px-1.5 text-left text-sm text-muted-foreground hover:bg-muted/60 hover:text-foreground touch:h-11",
        className,
      )}
    >
      <PlusIcon className="size-4" />
      {t("newPage")}
    </button>
  );
}

// Where a dragged row or card would land, read from the pointer.
function useDropLine() {
  const [over, setOver] = useState<{ id: string; after: boolean } | null>(null);
  const onOver = (e: DragEvent, id: string) => {
    e.preventDefault();
    const box = (e.currentTarget as HTMLElement).getBoundingClientRect();
    const after = e.clientY > box.top + box.height / 2;
    if (over?.id !== id || over.after !== after) setOver({ id, after });
  };
  return { over, setOver, onOver };
}

const lineClass = (on: boolean, after: boolean) =>
  on
    ? after
      ? "shadow-[0_2px_0_0_var(--color-primary)]"
      : "shadow-[0_-2px_0_0_var(--color-primary)]"
    : "";

function ListView({
  page,
  children,
  readOnly,
  fresh,
  done,
  create,
  drag,
  setDrag,
}: ViewProps) {
  const { state, act } = useStore();
  const app = useApp();
  const sheet = page.sheet;
  const { over, setOver, onOver } = useDropLine();
  const drop = () => {
    if (drag?.kind === "row" && over) {
      const at = children.findIndex((c) => c.id === over.id);
      const before = over.after ? (children[at + 1]?.id ?? null) : over.id;
      if (before !== drag.id) act.movePage(drag.id, page.id, before);
    }
    setOver(null);
    setDrag(null);
  };
  return (
    <div className="flex flex-col">
      {children.map((c) => (
        <div
          key={c.id}
          onDragOver={(e) => drag?.kind === "row" && onOver(e, c.id)}
          onDrop={drop}
          className={cn(
            "group/row relative flex h-9 items-center gap-3 border-b border-border/50 px-1 touch:h-12",
            drag?.id === c.id && "opacity-40",
            lineClass(over?.id === c.id, !!over?.after),
          )}
        >
          {!readOnly && (
            <span
              draggable
              onDragStart={() => setDrag({ kind: "row", id: c.id })}
              className={cn(
                "absolute -left-6 cursor-grab text-muted-foreground",
                reveal(app.design, "row"),
              )}
            >
              <GripVerticalIcon className="size-4" />
            </span>
          )}
          <Title
            item={c}
            editing={c.id === fresh}
            done={done}
            className="flex-1 self-stretch text-base"
          />
          <span className="flex shrink-0 items-center gap-3 text-sm text-muted-foreground">
            {sheet
              .filter((d) => c.values[d.id] !== undefined)
              .slice(0, 3)
              .map((d) => (
                <ValueText key={d.id} def={d} value={c.values[d.id]} />
              ))}
            {childrenOf(state, c.id).length > 0 && (
              <span className="text-xs text-muted-foreground">
                {childrenOf(state, c.id).length}
              </span>
            )}
          </span>
        </div>
      ))}
      {!readOnly && <NewRow onClick={() => create()} className="mt-1" />}
    </div>
  );
}

// The bot that last set one of a row's values, for the face at its end.
const botOf = (table: Page, row: Page) =>
  table.sheet
    .map((d) => row.valueBy[d.id])
    .find((by) => by && by !== ME && person(by)?.bot);

function TableView({
  page,
  children,
  readOnly,
  fresh,
  done,
  create,
  drag,
  setDrag,
}: ViewProps) {
  const { t } = useT();
  const { act } = useStore();
  const app = useApp();
  const name = useName();
  const { over, setOver, onOver } = useDropLine();
  const [colOver, setColOver] = useState<string | null>(null);
  const dropRow = () => {
    if (drag?.kind === "row" && over) {
      const at = children.findIndex((c) => c.id === over.id);
      const before = over.after ? (children[at + 1]?.id ?? null) : over.id;
      if (before !== drag.id) act.movePage(drag.id, page.id, before);
    }
    setOver(null);
    setDrag(null);
  };
  const dropCol = (target: string) => {
    if (drag?.kind === "prop" && drag.id !== target)
      act.moveProp(
        page.id,
        drag.id,
        page.sheet.findIndex((d) => d.id === target),
      );
    setColOver(null);
    setDrag(null);
  };
  return (
    <ScrollRow className="-mx-1 pb-2">
      <table className="w-full min-w-max border-collapse text-sm">
        <thead>
          <tr className="group/item border-b border-border/70 text-left">
            <th className="w-[30%] min-w-40 py-1 pr-2 font-normal text-muted-foreground">
              <span className="px-1.5">{t("title")}</span>
            </th>
            {page.sheet.map((d) => (
              <th
                key={d.id}
                draggable={!readOnly}
                onDragStart={() => setDrag({ kind: "prop", id: d.id })}
                onDragOver={(e) => {
                  if (drag?.kind !== "prop") return;
                  e.preventDefault();
                  setColOver(d.id);
                }}
                onDrop={() => dropCol(d.id)}
                className={cn(
                  "min-w-[8.5rem] py-1 pr-2 font-normal",
                  drag?.id === d.id && "opacity-40",
                  colOver === d.id &&
                    "shadow-[-2px_0_0_0_var(--color-primary)]",
                )}
              >
                {readOnly ? (
                  <span className="px-1.5 text-muted-foreground">{d.name}</span>
                ) : (
                  <PropName owner={page.id} def={d} />
                )}
              </th>
            ))}
            {!readOnly && (
              <th className="w-24 py-1 font-normal">
                <AddProp owner={page.id} />
              </th>
            )}
          </tr>
        </thead>
        <tbody>
          {children.map((c) => (
            <tr
              key={c.id}
              onDragOver={(e) => drag?.kind === "row" && onOver(e, c.id)}
              onDrop={dropRow}
              className={cn(
                "group/row border-b border-border/50",
                drag?.id === c.id && "opacity-40",
                lineClass(over?.id === c.id, !!over?.after),
              )}
            >
              <td className="relative py-0.5 pr-2">
                {!readOnly && (
                  <span
                    draggable
                    onDragStart={() => setDrag({ kind: "row", id: c.id })}
                    className={cn(
                      "absolute top-2 -left-5 cursor-grab text-muted-foreground",
                      reveal(app.design, "row"),
                    )}
                  >
                    <GripVerticalIcon className="size-4" />
                  </span>
                )}
                <div className="flex items-center gap-1 px-1.5">
                  {readOnly || c.id !== fresh ? (
                    <EditableTitleCell item={c} readOnly={readOnly} />
                  ) : (
                    <Title
                      item={c}
                      editing
                      done={done}
                      className="flex-1 text-sm"
                    />
                  )}
                  <button
                    type="button"
                    aria-label={t("open")}
                    title={t("open")}
                    onClick={() => app.go(c.id)}
                    className={cn(
                      "flex size-6 shrink-0 items-center justify-center rounded text-muted-foreground hover:bg-muted touch:size-11",
                      reveal(app.design, "row"),
                    )}
                  >
                    <ArrowUpRightIcon className="size-3.5" />
                  </button>
                </div>
              </td>
              {page.sheet.map((d) => (
                <td key={d.id} className="py-0.5 pr-2">
                  {readOnly ? (
                    <span className="px-1.5">
                      <ValueText def={d} value={c.values[d.id] ?? null} />
                    </span>
                  ) : (
                    <PropValue owner={page.id} def={d} page={c} quiet />
                  )}
                </td>
              ))}
              {!readOnly && (
                <td className="py-0.5">
                  {botOf(page, c) && (
                    <span
                      title={t("botEdited", {
                        bot: name(botOf(page, c)!),
                        when: ago(t, c.at),
                      })}
                      className="flex pl-1.5 opacity-60"
                    >
                      <Face id={botOf(page, c)!} size={14} />
                    </span>
                  )}
                </td>
              )}
            </tr>
          ))}
        </tbody>
      </table>
      {!readOnly && <NewRow onClick={() => create()} />}
    </ScrollRow>
  );
}

// A title cell written in place, as a spreadsheet's is; the arrow
// beside it opens the page.
function EditableTitleCell({
  item,
  readOnly,
}: {
  item: Page;
  readOnly: boolean;
}) {
  const { t } = useT();
  const { act } = useStore();
  return (
    <Editable
      plain
      readOnly={readOnly}
      html={item.title}
      label={t("untitled")}
      placeholder={t("untitled")}
      onChange={(v) => act.setTitle(item.id, v)}
      onKeyDown={(e) => {
        if (e.nativeEvent.isComposing || e.keyCode === 229) return;
        if (e.key === "Enter") {
          e.preventDefault();
          e.currentTarget.blur();
        }
      }}
      className="min-h-7 py-1 text-sm font-medium data-[empty=true]:before:content-[attr(data-placeholder)]"
    />
  );
}

// The properties a board can be grouped by, and its columns' keys.
const groupable = (d: PropDef) =>
  d.kind === "status" || d.kind === "select" || d.kind === "person";

function columnsOf(def: PropDef): string[] {
  if (def.kind === "status") return [...STATUSES];
  if (def.kind === "person") return [...PEOPLE.map((p) => p.id), ""];
  return [...(def.options ?? []).map((o) => o.id), ""];
}

function BoardView({
  page,
  children,
  readOnly,
  fresh,
  done,
  create,
  drag,
  setDrag,
}: ViewProps) {
  const { t } = useT();
  const { act } = useStore();
  const name = useName();
  const group =
    page.sheet.find((d) => d.id === page.group && groupable(d)) ??
    page.sheet.find(groupable);

  // A board needs something to group by; the first board of a page
  // makes a status for it rather than asking.
  useEffect(() => {
    if (group || readOnly) return;
    const made = act.addProp(page.id, t("kind.status"), "status");
    act.setGroup(page.id, made.id);
  }, [group, readOnly, act, page.id, t]);

  const keys = useMemo(() => {
    if (!group) return [];
    const all = columnsOf(group);
    const ordered = (page.columns ?? []).filter((k) => all.includes(k));
    return [...ordered, ...all.filter((k) => !ordered.includes(k))];
  }, [group, page.columns]);
  const [over, setOver] = useState<{
    column: string;
    before: string | null;
  } | null>(null);
  const [colOver, setColOver] = useState<string | null>(null);
  if (!group) return null;

  const valueOf = (c: Page) => {
    const v = c.values[group.id];
    return v === undefined || v === null
      ? group.kind === "status"
        ? "planned"
        : ""
      : String(v);
  };
  const label = (key: string) => {
    if (group.kind === "status") return t(`status.${key}` as "status.done");
    if (group.kind === "person") return key ? name(key) : t("noValue");
    return group.options?.find((o) => o.id === key)?.name ?? t("noValue");
  };
  const dropCard = () => {
    if (drag?.kind === "card" && over) {
      act.setValue(drag.id, group.id, over.column === "" ? null : over.column);
      act.movePage(drag.id, page.id, over.before);
    }
    if (drag?.kind === "column" && colOver && drag.id !== colOver) {
      const next = keys.filter((k) => k !== drag.id);
      next.splice(next.indexOf(colOver), 0, drag.id);
      act.setColumns(page.id, next);
    }
    setOver(null);
    setColOver(null);
    setDrag(null);
  };

  return (
    <ScrollRow className="-mx-1 flex gap-3 pb-3">
      {keys.map((key) => {
        const cards = children.filter((c) => valueOf(c) === key);
        if (!cards.length && key === "") return null;
        return (
          <div
            key={key || "none"}
            onDragOver={(e) => {
              if (drag?.kind === "column") {
                e.preventDefault();
                setColOver(key);
              } else if (drag?.kind === "card") {
                e.preventDefault();
                if (over?.column !== key || over.before !== null)
                  if (!(e.target as HTMLElement).closest("[data-card]"))
                    setOver({ column: key, before: null });
              }
            }}
            onDrop={dropCard}
            className={cn(
              "group/item flex min-w-[10.5rem] flex-1 basis-0 flex-col gap-1.5 rounded-lg p-1.5 transition-colors",
              over?.column === key && drag?.kind === "card" && "bg-muted/50",
              colOver === key && "shadow-[-2px_0_0_0_var(--color-primary)]",
              drag?.id === key && "opacity-40",
            )}
          >
            <div
              draggable={!readOnly}
              onDragStart={() => setDrag({ kind: "column", id: key })}
              className="flex h-7 cursor-grab items-center gap-2 px-1 text-sm active:cursor-grabbing"
            >
              {group.kind === "status" && (
                <span className={cn("size-2 rounded-full", STATUS_DOT[key])} />
              )}
              {group.kind === "person" && key && <Face id={key} size={16} />}
              {group.kind === "select" && key ? (
                <span
                  className={cn("rounded px-1.5 py-px", optionTone(group, key))}
                >
                  {label(key)}
                </span>
              ) : (
                <span className="font-medium">{label(key)}</span>
              )}
              <span className="text-muted-foreground">{cards.length}</span>
            </div>
            {cards.map((c) => (
              <div
                key={c.id}
                data-card
                draggable={!readOnly && c.id !== fresh}
                onDragStart={() => setDrag({ kind: "card", id: c.id })}
                onDragOver={(e) => {
                  if (drag?.kind !== "card") return;
                  e.preventDefault();
                  const box = e.currentTarget.getBoundingClientRect();
                  const after = e.clientY > box.top + box.height / 2;
                  const at = cards.indexOf(c);
                  const before = after ? (cards[at + 1]?.id ?? null) : c.id;
                  if (over?.column !== key || over.before !== before)
                    setOver({ column: key, before });
                }}
                className={cn(
                  "flex cursor-grab flex-col gap-1.5 rounded-lg bg-card px-3 py-2.5 shadow-[0_0_0_1px_var(--color-border)] transition-shadow hover:shadow-[0_1px_3px_0_rgb(0_0_0/0.08),0_0_0_1px_var(--color-border)] active:cursor-grabbing",
                  drag?.id === c.id && "opacity-40",
                  over?.column === key &&
                    over.before === c.id &&
                    "shadow-[0_-2px_0_0_var(--color-primary),0_0_0_1px_var(--color-border)]",
                )}
              >
                <Title
                  item={c}
                  editing={c.id === fresh}
                  done={done}
                  className="min-h-6 text-sm font-medium touch:min-h-11"
                />
                <CardMeta page={page} item={c} skip={group.id} />
              </div>
            ))}
            {!readOnly && (
              <NewRow
                onClick={() => create(key === "" ? {} : { [group.id]: key })}
              />
            )}
          </div>
        );
      })}
    </ScrollRow>
  );
}

// The faint line under a card's title: the values worth a glance.
function CardMeta({
  page,
  item,
  skip,
}: {
  page: Page;
  item: Page;
  skip: string;
}) {
  const shown = page.sheet.filter(
    (d) =>
      d.id !== skip && item.values[d.id] !== undefined && d.kind !== "text",
  );
  if (!shown.length) return null;
  return (
    <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-muted-foreground">
      {shown.map((d) => (
        <ValueText key={d.id} def={d} value={item.values[d.id]} />
      ))}
    </div>
  );
}

function CalendarView({
  page,
  children,
  readOnly,
  fresh,
  done,
  create,
  drag,
  setDrag,
}: ViewProps) {
  const { t, lang } = useT();
  const { state, act } = useStore();
  const app = useApp();
  const date =
    page.sheet.find((d) => d.id === page.dateProp && d.kind === "date") ??
    page.sheet.find((d) => d.kind === "date");
  const [month, setMonth] = useState(() => {
    const d = new Date();
    return new Date(d.getFullYear(), d.getMonth(), 1);
  });
  const [over, setOver] = useState<string | null>(null);

  // A calendar needs a date to place pages on; the first calendar of a
  // page makes one.
  useEffect(() => {
    if (date || readOnly) return;
    const made = act.addProp(page.id, t("kind.date"), "date");
    act.setDateProp(page.id, made.id);
  }, [date, readOnly, act, page.id, t]);
  if (!date) return null;

  const first = new Date(month);
  first.setDate(1 - first.getDay());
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
                  const was = state.pages[drag.id]?.values[date.id];
                  const span = spanDays(was);
                  if (span && isSpan(was)) {
                    const length =
                      (Date.parse(span[1]) - Date.parse(span[0])) / 86400000;
                    const end = new Date(Date.parse(iso));
                    end.setDate(end.getDate() + length);
                    act.setValue(drag.id, date.id, {
                      start: iso + was.start.slice(10),
                      end: was.end
                        ? isoDay(end) + was.end.slice(10)
                        : undefined,
                    });
                  } else act.setValue(drag.id, date.id, { start: iso });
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
                      reveal(app.design, "item"),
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
